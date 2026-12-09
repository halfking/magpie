#!/usr/bin/env python3
"""注册脚本的结论口径回归测试（2026-12-09 审计轮）。

被测的是 magpie_gateway_register.py 给出的结论与退出码：失败不能被记成
ok，各步的失败都要计入退出码。网关侧用桩对象替掉，不碰网络（仓内规矩：
测试不碰真网）。

跑：python3 scripts/gateway-register/test_verdicts.py
"""
import argparse
import importlib.util
import io
import os
import sys
import unittest
from contextlib import redirect_stdout

HERE = os.path.dirname(os.path.abspath(__file__))
_spec = importlib.util.spec_from_file_location(
    "mgre", os.path.join(HERE, "magpie_gateway_register.py"))
mgre = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(mgre)


class FakeGateway:
    """替掉真网关：按脚本会走的路径回答案，并记住调过的接口。"""

    def __init__(self, base, secret=None, admin_user=None, admin_password=None):
        self.base = base
        self.calls = []
        self.existing = None
        self.post_status = 201
        self.post_body = {"id": "p-1"}
        self.patch_status = 200
        self.cred_status = 201
        self.cred_fail_labels = set()
        self.usage_status = 200

    def find_by_code(self, code):
        return self.existing

    def api(self, method, path, body=None):
        self.calls.append((method, path))
        if method == "POST" and path == "/api/providers":
            return self.post_status, self.post_body
        if method == "PATCH":
            return self.patch_status, {}
        if method == "POST" and path.endswith("/credentials"):
            if (body or {}).get("label") in self.cred_fail_labels:
                return 500, {}
            return self.cred_status, {"id": "c-1"}
        if method == "POST" and path.endswith("/models"):
            return 200, {}
        if path.startswith("/api/usage/providers/"):
            return self.usage_status, {}
        return 200, {}

    def credentials(self, pid):
        return []

    def bindings(self, pid, cid):
        return []


def args(**over):
    a = argparse.Namespace(
        gateway="https://gateway.example",
        magpie="http://192.168.31.36:3426",
        secret="s3cret",
        gateway_admin_user=None,
        gateway_admin_password=None,
        test_key="test-key",
        magpie_caller_key="caller-key",
        magpie_config_dir="/nonexistent",
        code="magpie-test",
        models="zcode/GLM-5.3",
        model="glm-5.3-flash",
        prompt=None,
        max_tokens=None,
        context_window=128000,
        cred_label="magpie-serve",
        serve_concurrency=3,
        probe_wait=0,
        evidence_out=None,
        allow_insecure_gateway=True,
    )
    for k, v in over.items():
        setattr(a, k, v)
    return a


class Verdicts(unittest.TestCase):
    def setUp(self):
        self.gateway = FakeGateway("https://gateway.example")
        self.orig_gateway = mgre.Gateway
        self.orig_identity = mgre.detect_identity
        self.orig_models = mgre.magpie_models
        self.orig_http = mgre.http_json
        mgre.Gateway = lambda *a, **k: self.gateway
        mgre.detect_identity = lambda url: {
            "platform": "linux", "hostname": "node", "fqdn": "node.local",
            "ip": "192.168.31.36", "code": "magpie-test"}
        mgre.magpie_models = lambda url, key: (200, ["zcode/GLM-5.3"])
        mgre.RECORD.clear()

    def tearDown(self):
        mgre.Gateway = self.orig_gateway
        mgre.detect_identity = self.orig_identity
        mgre.magpie_models = self.orig_models
        mgre.http_json = self.orig_http

    def run_cmd(self, fn, a):
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = fn(a)
        return rc, buf.getvalue()

    def results(self):
        return [line.split("=", 1)[1] for line in mgre.RECORD
                if line.startswith("VERIFY_REGISTER_RESULT=")]

    def test_patch_failure_is_not_recorded_as_ok(self):
        # 幂等重跑时 PATCH 被拒：base_url 没收敛，结论不能是 ok
        self.gateway.existing = {"id": "p-1", "display_name": "old",
                                 "base_url": "http://192.168.31.30:3425/v1"}
        self.gateway.patch_status = 403
        rc, _ = self.run_cmd(mgre.cmd_register, args())
        self.assertEqual(rc, 1)
        self.assertEqual(self.results(), ["fail-patch-http403"])

    def test_create_without_provider_id_is_not_recorded_as_ok(self):
        # 网关改了响应信封：没有 provider id 就是什么都没注册
        self.gateway.post_body = {"provider": {"id": None}}
        rc, _ = self.run_cmd(mgre.cmd_register, args())
        self.assertEqual(rc, 1)
        self.assertEqual(self.results(), ["fail-no-provider-id"])

    def test_conflict_converges_by_patch(self):
        # POST 409（已存在）：按 code 找到它并 PATCH 收敛，而不是失败退出
        self.gateway.post_status = 409
        self.gateway.existing = {"id": "p-1", "display_name": "old",
                                 "base_url": "http://192.168.31.30:3425/v1"}
        rc, _ = self.run_cmd(mgre.cmd_register, args())
        self.assertEqual(rc, 0)
        self.assertEqual(self.results(), ["ok"])
        self.assertIn(("PATCH", "/api/providers/p-1"), self.gateway.calls)

    def test_credential_failure_has_one_register_result(self):
        # 一条凭据都没成：结论行不能没有
        self.gateway.cred_fail_labels = {"magpie-serve", "magpie-trial"}
        rc, _ = self.run_cmd(mgre.cmd_register, args())
        self.assertEqual(rc, 1)
        self.assertEqual(self.results(), ["fail-cred"])
        self.assertTrue(any(line.startswith("VERIFY_CREDENTIAL_FAIL_HTTP=500")
                            for line in mgre.RECORD))

    def test_partial_when_one_credential_failed(self):
        # serve 凭据失败、trial 成了：结论记 partial，REGISTER_RESULT 只有一行
        self.gateway.cred_fail_labels = {"magpie-serve"}
        a = args(models="zcode/GLM-5.3-Flash-Trial")
        rc, _ = self.run_cmd(mgre.cmd_register, a)
        self.assertEqual(rc, 1)
        self.assertEqual(self.results(), ["partial"])

    def test_all_counts_the_quota_failure(self):
        # e2e 成功但余量没同步：一条龙不能报成功
        def fake_http(method, url, body=None, headers=None, timeout=30):
            return 200, {"choices": [{"message": {"content": "GATEWAY-E2E-OK"}}]}
        mgre.http_json = fake_http
        orig_quota = mgre.cmd_quota
        mgre.cmd_quota = lambda a: 1
        try:
            rc, _ = self.run_cmd(mgre.cmd_all, args())
        finally:
            mgre.cmd_quota = orig_quota
        self.assertEqual(rc, 1)

    def test_all_counts_the_usage_failure(self):
        def fake_http(method, url, body=None, headers=None, timeout=30):
            return 200, {"choices": [{"message": {"content": "GATEWAY-E2E-OK"}}]}
        mgre.http_json = fake_http
        orig_usage = mgre.cmd_usage
        mgre.cmd_usage = lambda a: 1
        try:
            rc, _ = self.run_cmd(mgre.cmd_all, args())
        finally:
            mgre.cmd_usage = orig_usage
        self.assertEqual(rc, 1)

    def test_lan_targets_bypass_the_system_proxy(self):
        # 同网段的 LAN 目标必须绕开系统代理：否则 caller key 随 Authorization
        # 头发给代理（2026-12-09 审计实测截获）
        for host in ("127.0.0.1", "localhost", "192.168.31.36", "10.1.2.3", "172.16.5.4"):
            self.assertTrue(mgre._bypass_proxy(host), host)
        for host in ("llm.itestu.cn", "1.1.1.1", "198.18.0.1", ""):
            self.assertFalse(mgre._bypass_proxy(host), host)


if __name__ == "__main__":
    unittest.main(verbosity=2)
