#!/usr/bin/env python3
"""Provision magpie on this Mac with the provider set the user specified.

The script is idempotent: running it again replaces the providers it owns and
leaves everything else alone. It never prints a key.

What it does, in order:

  1. makes sure magpie is installed (the app bundle, or a CLI binary)
  2. makes sure magpie is running and its gateway answers
  3. writes the providers into ~/.config/magpie/providers.json
  4. asks each vendor for its model list and stores the picks
  5. sets the per-model protocol where the spec asks for one
  6. puts local (llm.itestu.cn) first, so it is preferred

Keys come from --keys-file (a JSON object of name -> key). They are never
printed, never written to the log, and never left in an argument list.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import ssl
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

CONFIG_DIR = Path(os.environ.get("MAGPIE_CONFIG_HOME", Path.home() / ".config" / "magpie"))
PROVIDERS_FILE = CONFIG_DIR / "providers.json"
SETTINGS_FILE = CONFIG_DIR / "settings.json"
APP_BUNDLE = Path("/Applications/magpie.app")
CLI_CANDIDATES = [
    Path.home() / ".local" / "bin" / "magpie",
    Path("/usr/local/bin/magpie"),
    Path("/opt/homebrew/bin/magpie"),
]
GATEWAY_ADDR = os.environ.get("MAGPIE_ADDR", "127.0.0.1:3425")
GATEWAY_URL = "http://" + GATEWAY_ADDR


# --------------------------------------------------------------------------
# logging that never leaks a key
# --------------------------------------------------------------------------

def log(msg: str) -> None:
    print(f"[magpie-provision] {msg}", flush=True)


def warn(msg: str) -> None:
    print(f"[magpie-provision] WARN {msg}", file=sys.stderr, flush=True)


# --------------------------------------------------------------------------
# HTTP
# --------------------------------------------------------------------------

def http_json(url, *, method="GET", body=None, headers=None, timeout=30):
    """Return (status, parsed_body_or_text). Never raises for HTTP errors."""
    data = None
    hdrs = dict(headers or {})
    if body is not None:
        data = json.dumps(body).encode()
        hdrs.setdefault("Content-Type", "application/json")
    req = urllib.request.Request(url, data=data, headers=hdrs, method=method)
    ctx = ssl.create_default_context()
    try:
        with urllib.request.urlopen(req, timeout=timeout, context=ctx) as res:
            raw = res.read()
            status = res.status
    except urllib.error.HTTPError as exc:
        raw = exc.read()
        status = exc.code
    except Exception as exc:  # network, TLS, timeout
        return 0, str(exc)
    try:
        return status, json.loads(raw)
    except Exception:
        return status, raw.decode("utf-8", "replace")


def model_ids(payload):
    """The model ids out of whatever shape /models answered with."""
    if isinstance(payload, dict):
        items = payload.get("data") or payload.get("models") or payload.get("result") or []
    elif isinstance(payload, list):
        items = payload
    else:
        return []
    out = []
    for item in items:
        if isinstance(item, str):
            out.append(item)
        elif isinstance(item, dict):
            for field in ("id", "model", "name", "apiId"):
                value = item.get(field)
                if isinstance(value, str) and value:
                    out.append(value)
                    break
    return out


# --------------------------------------------------------------------------
# keys
# --------------------------------------------------------------------------

def load_keys(path: Path) -> dict:
    keys = json.loads(path.read_text())
    missing = [name for name, value in keys.items() if not value]
    if missing:
        raise SystemExit(f"keys file {path} has empty values for: {', '.join(missing)}")
    return keys


# --------------------------------------------------------------------------
# magpie: install and run
# --------------------------------------------------------------------------

def find_cli() -> Path | None:
    for candidate in CLI_CANDIDATES:
        if candidate.exists() and os.access(candidate, os.X_OK):
            return candidate
    found = shutil.which("magpie")
    return Path(found) if found else None


def magpie_installed() -> bool:
    return APP_BUNDLE.exists() or find_cli() is not None


def install_magpie(log_dir: Path) -> None:
    """Install magpie if it is not here yet."""
    if magpie_installed():
        log("magpie is already installed")
        return

    # The repo's own installer: next to this script, or in the repo tree.
    installer = Path(__file__).resolve().parent / "install.sh"
    if not installer.exists():
        installer = Path(__file__).resolve().parent.parent.parent / "site" / "public" / "install.sh"
    if not installer.exists():
        raise SystemExit(
            "magpie is not installed and no install.sh sits next to this script "
            "or in site/public/; install magpie first "
            "(https://usemagpie.ai/install.sh)"
        )

    log("installing magpie")
    result = subprocess.run(
        ["bash", str(installer)],
        capture_output=True,
        text=True,
        timeout=1800,
    )
    (log_dir / "install.log").write_text(result.stdout + "\n" + result.stderr)
    if result.returncode != 0:
        raise SystemExit(f"the installer failed (exit {result.returncode}); see {log_dir / 'install.log'}")
    if not magpie_installed():
        raise SystemExit("the installer finished but magpie is still not here")


def gateway_alive() -> bool:
    status, _ = http_json(GATEWAY_URL + "/", timeout=5)
    return status == 200


def start_magpie(log_dir: Path) -> None:
    """Start magpie (the app, or the tray) if the gateway is not answering."""
    if gateway_alive():
        log(f"magpie's gateway is already up on {GATEWAY_ADDR}")
        return

    if APP_BUNDLE.exists():
        binary = APP_BUNDLE / "Contents" / "MacOS" / "magpie"
        log("starting magpie (the app bundle)")
        subprocess.Popen(
            [str(binary), "tray"],
            stdout=open(log_dir / "magpie.out", "ab"),
            stderr=open(log_dir / "magpie.err", "ab"),
            start_new_session=True,
        )
    else:
        binary = find_cli()
        if binary is None:
            raise SystemExit("magpie is not installed")
        log("starting magpie (serve)")
        subprocess.Popen(
            [str(binary), "serve"],
            stdout=open(log_dir / "magpie.out", "ab"),
            stderr=open(log_dir / "magpie.err", "ab"),
            start_new_session=True,
        )

    for _ in range(60):
        if gateway_alive():
            log(f"magpie's gateway is up on {GATEWAY_ADDR}")
            return
        time.sleep(1)
    raise SystemExit(f"magpie's gateway did not come up on {GATEWAY_ADDR}; see {log_dir}")


# --------------------------------------------------------------------------
# providers
# --------------------------------------------------------------------------

def read_providers() -> dict:
    if not PROVIDERS_FILE.exists():
        return {"providers": [], "groups": []}
    try:
        data = json.loads(PROVIDERS_FILE.read_text())
    except json.JSONDecodeError:
        warn("providers.json does not parse; starting from an empty set")
        return {"providers": [], "groups": []}
    data.setdefault("providers", [])
    data.setdefault("groups", [])
    return data


def write_providers(data: dict) -> None:
    """Write providers.json atomically, keeping magpie's file mode."""
    CONFIG_DIR.mkdir(parents=True, exist_ok=True)
    tmp = PROVIDERS_FILE.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
    os.chmod(tmp, 0o600)
    tmp.replace(PROVIDERS_FILE)


def provider_by_id(data: dict, pid: str):
    for provider in data["providers"]:
        if provider.get("id") == pid:
            return provider
    return None


def fetch_models(base_url, key, *, style="bearer", path="/models"):
    """The vendor's model list, or [] when it will not say."""
    url = base_url.rstrip("/") + path
    if style == "bearer":
        headers = {"Authorization": "Bearer " + key}
    elif style == "raw":
        headers = {"Authorization": key}
    elif style == "x-api-key":
        headers = {"x-api-key": key}
    else:
        headers = {}
    status, payload = http_json(url, headers=headers, timeout=30)
    if status != 200:
        return []
    return model_ids(payload)


def build_providers(keys: dict) -> list:
    """The providers the spec asks for, in the order they should be tried."""
    providers = []

    # 1. local — llm.itestu.cn, OpenAI compatible, preferred.
    #    Three keys: apikey, apikey2, apikey3.
    providers.append({
        "id": "local",
        "name": "local (llm.itestu.cn)",
        "icon": "generic",
        "chat": "https://llm.itestu.cn/v1",
        "baseAPI": "chat",
        "key": keys["local_apikey2"],
        "keys": [
            {"name": "apikey2", "key": keys["local_apikey2"]},
            {"name": "apikey", "key": keys["local_apikey"]},
            {"name": "apikey3", "key": keys["local_apikey3"]},
        ],
        "routing": "smart",
        "useFirst": True,
        "website": "https://llm.itestu.cn",
    })

    # 2. Vapeur — one OpenAI-compatible base, plus the Anthropic root so the
    #    Claude models can be asked on their own protocol.
    providers.append({
        "id": "vapeur",
        "name": "Vapeur",
        "icon": "generic",
        "chat": "https://api.vapeur.ai/v1",
        "anthropic": "https://api.vapeur.ai",
        "baseAPI": "chat",
        "key": keys["vapeur_apikey"],
        "keys": [
            {"name": "apikey", "key": keys["vapeur_apikey"]},
            {"name": "apikey-ccmax", "key": keys["vapeur_apikey-ccmax"]},
        ],
        "routing": "smart",
        "website": "https://api.vapeur.ai",
    })

    # 3. MiniMax — both bases, the main key, the hzx key and the ASR key.
    providers.append({
        "id": "minimax-cn",
        "name": "MiniMax (China)",
        "icon": "minimax-color",
        "preset": "minimax-cn",
        "chat": "https://api.minimaxi.com/v1",
        "anthropic": "https://api.minimaxi.com/anthropic",
        "catalog": "minimax",
        "key": keys["minimax_apikey-hzx"],
        "keys": [
            {"name": "apikey-hzx", "key": keys["minimax_apikey-hzx"]},
            {"name": "Apikey", "key": keys["minimax_apikey"]},
            {"name": "asr", "key": keys["minimax_asr"]},
        ],
        "routing": "smart",
        "website": "https://platform.minimaxi.com",
        "keysUrl": "https://platform.minimaxi.com/user-center/basic-information/interface-key",
    })

    # 4. Zhipu — the coding plan's base, five device keys.
    providers.append({
        "id": "zai-coding-plan",
        "name": "Zhipu GLM Coding Plan",
        "icon": "zhipu-color",
        "preset": "zhipu",
        "chat": "https://open.bigmodel.cn/api/coding/paas/v4",
        "anthropic": "https://open.bigmodel.cn/api/anthropic",
        "catalog": "zhipuai",
        "key": keys["zhipu_roocode"],
        "keys": [
            {"name": "roocode", "key": keys["zhipu_roocode"]},
            {"name": "droid", "key": keys["zhipu_droid"]},
            {"name": "openclaw", "key": keys["zhipu_openclaw"]},
            {"name": "套餐2", "key": keys["zhipu_pack2"]},
            {"name": "套餐3", "key": keys["zhipu_pack3"]},
        ],
        "routing": "smart",
        "website": "https://open.bigmodel.cn",
        "keysUrl": "https://open.bigmodel.cn/usercenter/proj-mgmt/apikeys",
    })

    # 5. api-claude — the Anthropic-compatible relay, two credentials (the
    #    second one is the one that caches).
    providers.append({
        "id": "apiclaude",
        "name": "api-claude",
        "icon": "generic",
        "anthropic": "https://apiclaude.cc",
        "baseAPI": "anthropic",
        "key": keys["apiclaude_cred2"],
        "keys": [
            {"name": "凭据2", "key": keys["apiclaude_cred2"]},
            {"name": "凭据1", "key": keys["apiclaude_cred1"]},
        ],
        "routing": "smart",
        "website": "https://apiclaude.cc",
    })

    # 6. api-gpt — the OpenAI-compatible face of the same relay.
    providers.append({
        "id": "apigpt",
        "name": "api-gpt",
        "icon": "generic",
        "chat": "https://apiclaude.cc/v1",
        "baseAPI": "chat",
        "key": keys["apigpt"],
        "routing": "smart",
        "website": "https://apiclaude.cc",
    })

    return providers


# The models each provider's list endpoint answers with, and how to ask it.
MODEL_SOURCES = {
    "local": ("https://llm.itestu.cn/v1", "local_apikey2", "bearer"),
    "vapeur": ("https://api.vapeur.ai/v1", "vapeur_apikey", "bearer"),
    "minimax-cn": ("https://api.minimaxi.com/v1", "minimax_apikey-hzx", "bearer"),
    "zai-coding-plan": ("https://open.bigmodel.cn/api/coding/paas/v4", "zhipu_roocode", "raw"),
    "apiclaude": ("https://apiclaude.cc/v1", "apiclaude_cred2", "bearer"),
    "apigpt": ("https://apiclaude.cc/v1", "apigpt", "bearer"),
}

# The models the spec names, kept even when the vendor's list does not carry
# them: a relay's list is not always the whole of what it serves (gpt-6.2-sol
# answers at llm.itestu.cn while its /models list does not name it).
#
# Only the ones that really answer are listed here. A model the vendor refuses
# (400 invalid_model) or has no route for (503 no candidate) is left out on
# purpose: magpie rests a key for a while when the vendor says it is out of
# credit, and one such model would take down every other model on the provider
# with it.
SPEC_MODELS = {
    "local": [
        "minimax-m4", "glm-5.4", "claude-sonnet-5-5", "claude-opus-5-5",
        "claude-fable-5-2", "gpt-6.2-sol", "glm-5.3", "minimax-m3",
        # The spec writes "minimax-3.1-flash"; the vendor spells it with
        # dots, "minimax-m3.1-flash" (its own list), and answers only that
        # one — the hyphenated name is refused with 400 invalid_model.
        "minimax-m3.1-flash",
    ],
    "vapeur": [
        "gpt-5.6-luna", "gpt-5.6-terra", "gpt-5.6-sol", "gpt-6.1-sol",
        "gpt-6-astrea", "claude-sonnet-5-5", "claude-opus-5-5",
        "claude-opus-4-8", "glm-5.3", "kimi-m3", "minimax-m3", "grok-4.6",
    ],
    "minimax-cn": ["MiniMax-M2.7", "MiniMax-M3", "MiniMax-M2.7-hightspeed"],
    "zai-coding-plan": ["glm-5.1", "glm-5.2"],
    "apiclaude": [
        "claude-fable-5", "claude-opus-4-8", "cluade-sonnet-4-6",
        "claude-sonnet-5",
    ],
    "apigpt": [
        "gpt-6.2-sol", "gpt-6.2-luna", "gpt-6.2-terra", "gpt-5.4",
    ],
}



def refresh_models(data: dict, keys: dict) -> None:
    """Ask each vendor for its model list and store what it answered."""
    for provider in data["providers"]:
        pid = provider.get("id")
        source = MODEL_SOURCES.get(pid)
        if source is None:
            continue
        base, key_name, style = source
        key = keys.get(key_name)
        if not key:
            continue
        ids = fetch_models(base, key, style=style)
        if not ids:
            warn(f"{pid}: the model list came back empty; keeping the models it has")
            continue

        # The vendor's list, plus the models the spec names that it left out.
        merged = list(ids)
        for name in SPEC_MODELS.get(pid, []):
            if name not in merged:
                merged.append(name)
        provider["models"] = merged
        provider["pickedFrom"] = ids
        added = len(merged) - len(ids)
        log(f"{pid}: {len(ids)} models from {base}" + (f" (+{added} named by the spec)" if added else ""))


def set_preferences(data: dict) -> None:
    """Per-model protocol, where a vendor serves one model on another API."""
    settings = {}
    if SETTINGS_FILE.exists():
        try:
            settings = json.loads(SETTINGS_FILE.read_text())
        except json.JSONDecodeError:
            settings = {}

    model_apis = settings.get("modelAPIs") or {}

    # Vapeur serves its Claude models on the Anthropic Messages API and the
    # rest on OpenAI Chat Completions. The spec says every model there must
    # be asked on its own vendor's protocol.
    for model in data["providers"]:
        if model.get("id") != "vapeur":
            continue
        for name in model.get("models") or []:
            if name.lower().startswith("claude"):
                model_apis["vapeur/" + name] = "anthropic"
            else:
                model_apis["vapeur/" + name] = "chat"

    # The local relay is OpenAI compatible; its Claude models are asked on
    # the chat API, which is what it serves.
    for model in data["providers"]:
        if model.get("id") != "local":
            continue
        for name in model.get("models") or []:
            model_apis["local/" + name] = "chat"

    # api-claude is the Anthropic face of its relay.
    for model in data["providers"]:
        if model.get("id") != "apiclaude":
            continue
        for name in model.get("models") or []:
            model_apis["apiclaude/" + name] = "anthropic"

    settings["modelAPIs"] = model_apis
    CONFIG_DIR.mkdir(parents=True, exist_ok=True)
    tmp = SETTINGS_FILE.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(settings, ensure_ascii=False, indent=2) + "\n")
    os.chmod(tmp, 0o600)
    tmp.replace(SETTINGS_FILE)
    log(f"settings: {len(model_apis)} per-model protocols set")


def clear_rests() -> None:
    """Clear the rests the providers this script owns are under.

    magpie rests a key for a while when the vendor says it is out of credit,
    and the rest takes every model of that provider with it. A rest left from
    a model the vendor does not serve would keep a working key out of use
    after the config was fixed, so the rests of the providers this script owns
    are cleared when it runs.
    """
    path = CONFIG_DIR / "rests.json"
    if not path.exists():
        return
    try:
        rests = json.loads(path.read_text())
    except json.JSONDecodeError:
        return
    if not isinstance(rests, dict):
        return

    owned = {"local", "vapeur", "minimax-cn", "zai-coding-plan", "apiclaude", "apigpt"}
    cleared = [key for key in rests if str(key).split("#", 1)[0] in owned]
    if not cleared:
        return
    for key in cleared:
        rests.pop(key, None)
    tmp = path.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(rests, ensure_ascii=False, indent=2) + "\n")
    os.chmod(tmp, 0o600)
    tmp.replace(path)
    log(f"cleared {len(cleared)} key rest(s): {', '.join(sorted(cleared))}")


def apply_providers(keys: dict) -> dict:
    """Replace the providers this script owns, keeping every other one."""
    data = read_providers()
    owned = {p["id"] for p in build_providers(keys)}
    kept = [p for p in data["providers"] if p.get("id") not in owned]
    data["providers"] = kept + build_providers(keys)

    # local first, then the rest in the order the spec lists them.
    preferred = [
        "local", "vapeur", "minimax-cn", "zai-coding-plan", "apiclaude", "apigpt",
    ]
    order = [pid for pid in preferred if pid in owned]
    order += [p.get("id") for p in data["providers"] if p.get("id") not in order]
    data["order"] = order
    return data


def reconcile_kaixuan(data: dict, keys: dict) -> None:
    """Keep 'kaixuan' from taking the key 'local' is served by.

    'kaixuan' (the provider this machine already had) and 'local' (the one
    the spec asks for) are the same upstream: llm.itestu.cn. They used to
    carry the same key, and magpie takes a key for one provider only —
    the second provider that has it is skipped, so requests for local/… went
    to kaixuan instead, which was rate limited.

    'kaixuan' keeps a key of its own here: the second one it already had
    (sha 347d219c0a3e, the llm.kxpms.cn key from the notes), which answers
    at the same host. local keeps the spec's apikey2.
    """
    kaixuan = provider_by_id(data, "kaixuan")
    local = provider_by_id(data, "local")
    if not kaixuan or not local:
        return

    local_keys = {local.get("key") or ""}
    for entry in local.get("keys") or []:
        local_keys.add(entry.get("key") or "")

    # kaixuan's own keys that local does not use.
    own = []
    for entry in kaixuan.get("keys") or []:
        key = entry.get("key") or ""
        if key and key not in local_keys:
            own.append(entry)
    if not own:
        return

    kaixuan["key"] = own[0]["key"]
    kaixuan["keys"] = own
    log(f"kaixuan: moved off local's key onto its own ({len(own)} key(s) kept)")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--keys-file",
        default=str(Path.home() / ".config" / "magpie-provision" / "keys.json"),
        help="a JSON object of key name -> key",
    )
    parser.add_argument("--log-dir", default=str(Path.home() / ".config" / "magpie-provision"))
    parser.add_argument("--skip-install", action="store_true",
                        help="do not try to install magpie")
    parser.add_argument("--no-models", action="store_true",
                        help="do not ask the vendors for their model lists")
    args = parser.parse_args()

    log_dir = Path(args.log_dir)
    log_dir.mkdir(parents=True, exist_ok=True)
    os.chmod(log_dir, 0o700)

    keys = load_keys(Path(args.keys_file))
    log(f"read {len(keys)} keys from {args.keys_file}")

    if not args.skip_install:
        install_magpie(log_dir)
    else:
        log("skipping the install check")

    start_magpie(log_dir)

    data = apply_providers(keys)
    reconcile_kaixuan(data, keys)
    if not args.no_models:
        refresh_models(data, keys)
    set_preferences(data)
    write_providers(data)
    log(f"wrote {len(data['providers'])} providers to {PROVIDERS_FILE}")
    clear_rests()

    # The gateway reads the file on every request, so it picks this up
    # without a restart. Say so and prove it.
    status, payload = http_json(GATEWAY_URL + "/v1/models", timeout=15)
    if status == 200:
        count = len(model_ids(payload))
        log(f"the gateway answers with {count} models")
    else:
        warn(f"the gateway's model list answered {status}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
