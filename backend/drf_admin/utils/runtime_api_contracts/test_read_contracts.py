"""Django 读接口运行时契约抽样测试。"""

from __future__ import annotations

from django.test import TestCase
from rest_framework.test import APIClient

from drf_admin.utils.runtime_api_contracts.helpers import (
    PAGE_SIZE_SAMPLE,
    READ_SAMPLE_KEYS,
    assert_response_fields,
    assert_success_payload,
    contracts_by_key,
    create_runtime_contract_departments,
    create_runtime_contract_user,
    sample_query_params,
)


class DjangoRuntimeReadApiContractTestCase(TestCase):
    """Django 关键读端点运行时响应必须满足共享端点目录。"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_runtime_contract_user()
        self.department = create_runtime_contract_departments()
        self.client.force_authenticate(user=self.user)

    def test_django_read_runtime_samples_match_endpoint_catalog(self):
        """关键读接口运行时响应必须满足端点目录声明的信封、分页和字段契约。"""
        contracts = contracts_by_key()
        for key in READ_SAMPLE_KEYS:
            contract = contracts[key]
            response = self.client.get(contract.path, sample_query_params(contract))
            data = assert_success_payload(response, contract)
            assert_response_fields(data, contract.response_fields)

        auth_info = assert_success_payload(
            self.client.get(contracts["auth_info"].path),
            contracts["auth_info"],
        )
        assert auth_info["roles"] == ["runtime-contract"]
        assert all(isinstance(code, str) for code in auth_info["roles"])
        assert isinstance(auth_info["perms"], list)
        assert "system:users:query" in auth_info["perms"]
        assert all(isinstance(perm, str) for perm in auth_info["perms"])
        assert "ROOT" not in auth_info["roles"]

        users_data = assert_success_payload(
            self.client.get(contracts["users_page"].path, {"pageNum": 1, "pageSize": PAGE_SIZE_SAMPLE}),
            contracts["users_page"],
        )
        assert len(users_data["list"]) == PAGE_SIZE_SAMPLE
        second_users_data = assert_success_payload(
            self.client.get(contracts["users_page"].path, {"pageNum": 2, "pageSize": PAGE_SIZE_SAMPLE}),
            contracts["users_page"],
        )
        assert users_data["total"] >= 2
        assert second_users_data["total"] == users_data["total"]
        assert len(second_users_data["list"]) == PAGE_SIZE_SAMPLE
        assert second_users_data["list"][0]["id"] != users_data["list"][0]["id"]

        depts_data = assert_success_payload(
            self.client.get(
                contracts["depts_tree"].path,
                {"search": self.department.name, "status": self.department.status},
            ),
            contracts["depts_tree"],
        )
        assert len(depts_data) == 1
        assert depts_data[0]["name"] == self.department.name
        assert depts_data[0]["status"] == self.department.status
