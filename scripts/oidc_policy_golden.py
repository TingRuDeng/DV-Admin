"""执行跨语言共享的 OIDC 策略 Golden JSON 向量。"""

from __future__ import annotations

import json
from datetime import datetime
from pathlib import Path
from typing import Any
from urllib.parse import parse_qs, urlsplit

import jwt.api_jwt

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_FIXTURE_PATH = ROOT / "tests/fixtures/oidc_policy_golden.json"
ERROR_CLASSIFICATIONS = {"provider_failed", "flow_invalid", "unknown_signing_key"}
URL_RESULT_FUNCTIONS = {"authorization_url", "discovery_url", "end_session_url"}
SUPPORTED_FUNCTIONS = {
    "authorization_url",
    "check_response_issuer",
    "discovery_url",
    "email_domain_allowed",
    "end_session_url",
    "id_token_from_response",
    "is_acceptable_username",
    "normalized_scopes",
    "pkce_challenge",
    "profile_from_claims",
    "read_flow_record",
    "settings_errors",
    "sha256_hex",
    "signing_algorithms",
    "state_key",
    "token_endpoint_auth_method",
    "token_request",
    "username_candidates",
    "validate_discovery",
    "verify_id_token",
}


def load_fixture(path: Path = DEFAULT_FIXTURE_PATH) -> dict[str, Any]:
    fixture = json.loads(Path(path).read_text(encoding="utf-8"))
    assert fixture.get("version") == 1, "Golden fixture version 必须为 1"
    assert isinstance(fixture.get("now"), (int, float)), "Golden fixture 缺少 now"
    assert isinstance(fixture.get("jwks"), dict), "Golden fixture 缺少 jwks"
    cases = fixture.get("cases")
    assert isinstance(cases, list) and cases, "Golden fixture 缺少 cases"
    return fixture


def _frozen_datetime_class(timestamp: float):
    class FrozenDateTime(datetime):
        @classmethod
        def now(cls, tz=None):
            return datetime.fromtimestamp(timestamp, tz=tz)

    return FrozenDateTime


def _resolve_refs(value: Any, jwks: dict[str, Any]) -> Any:
    if isinstance(value, dict):
        if set(value) == {"$jwks"}:
            name = value["$jwks"]
            assert name in jwks, f"未知 JWKS 引用 {name}"
            return jwks[name]
        return {key: _resolve_refs(item, jwks) for key, item in value.items()}
    if isinstance(value, list):
        return [_resolve_refs(item, jwks) for item in value]
    return value


def _url_parts(value: str) -> dict[str, Any]:
    parts = urlsplit(value)
    return {
        "scheme": parts.scheme,
        "netloc": parts.netloc,
        "path": parts.path,
        "query": parse_qs(parts.query, keep_blank_values=True),
        "fragment": parts.fragment,
    }


def _assert_url_matches(case_id: str, actual: Any, expected: Any) -> None:
    if expected is None:
        assert actual is None, f"{case_id}: 期望 None，实际 {actual!r}"
        return
    assert isinstance(actual, str), f"{case_id}: 期望 URL 字符串，实际 {actual!r}"
    assert _url_parts(actual) == _url_parts(expected), (
        f"{case_id}: URL 不匹配\n期望 {expected}\n实际 {actual}"
    )


def _assert_result(case_id: str, function_name: str, actual: Any, expected: Any) -> None:
    if function_name in URL_RESULT_FUNCTIONS:
        _assert_url_matches(case_id, actual, expected)
        return
    if function_name == "token_request":
        assert isinstance(actual, (tuple, list)) and len(actual) == 3, (
            f"{case_id}: token_request 返回值格式错误"
        )
        expected_url, expected_form, expected_headers = expected
        _assert_url_matches(case_id, actual[0], expected_url)
        assert actual[1] == expected_form, (
            f"{case_id}: token_request form 不匹配\n期望 {expected_form}\n实际 {actual[1]}"
        )
        assert actual[2] == expected_headers, (
            f"{case_id}: token_request headers 不匹配\n期望 {expected_headers}\n实际 {actual[2]}"
        )
        return
    assert actual == expected, f"{case_id}: 结果不匹配\n期望 {expected!r}\n实际 {actual!r}"


def _classify_error(policy: Any, error: Exception) -> str | None:
    if isinstance(error, policy.UnknownSigningKey):
        return "unknown_signing_key"
    if isinstance(error, policy.OidcError):
        if error.message == policy.MESSAGE_FLOW_INVALID:
            return "flow_invalid"
        if error.message == policy.MESSAGE_PROVIDER_FAILED:
            return "provider_failed"
    return None


def run_golden_vectors(policy: Any, fixture_path: Path = DEFAULT_FIXTURE_PATH) -> int:
    fixture = load_fixture(fixture_path)
    original_datetime = jwt.api_jwt.datetime
    jwt.api_jwt.datetime = _frozen_datetime_class(fixture["now"])
    try:
        for case in fixture["cases"]:
            case_id = case.get("id")
            assert isinstance(case_id, str) and case_id, "Golden case 缺少 id"
            function_name = case.get("function")
            if function_name not in SUPPORTED_FUNCTIONS:
                raise AssertionError(f"{case_id}: 未知 Golden 函数 {function_name!r}")
            assert hasattr(policy, function_name), f"{case_id}: 策略模块缺少 {function_name}"
            args = _resolve_refs(case.get("args", {}), fixture["jwks"])
            assert isinstance(args, dict), f"{case_id}: args 必须为对象"
            has_expect = "expect" in case
            has_error = "error" in case
            assert has_expect != has_error, f"{case_id}: 必须且只能提供 expect 或 error"
            expected_error = case.get("error")
            if has_error and expected_error not in ERROR_CLASSIFICATIONS:
                raise AssertionError(
                    f"{case_id}: 未知错误分类 {expected_error!r}"
                )

            function = getattr(policy, function_name)
            try:
                actual = function(**args)
            except Exception as error:  # noqa: BLE001 - 执行器需要区分预期策略错误与意外异常
                if has_expect:
                    raise AssertionError(
                        f"{case_id}: 期望成功，实际抛出 {type(error).__name__}: {error}"
                    ) from error
                actual_error = _classify_error(policy, error)
                if actual_error is None:
                    raise AssertionError(
                        f"{case_id}: 抛出未分类异常 {type(error).__name__}: {error}"
                    ) from error
                assert actual_error == expected_error, (
                    f"{case_id}: 期望错误 {expected_error}，实际 {actual_error}"
                )
            else:
                if has_error:
                    raise AssertionError(
                        f"{case_id}: 期望错误 {expected_error}，实际返回 {actual!r}"
                    )
                _assert_result(case_id, function_name, actual, case["expect"])
    finally:
        jwt.api_jwt.datetime = original_datetime
    return len(fixture["cases"])
