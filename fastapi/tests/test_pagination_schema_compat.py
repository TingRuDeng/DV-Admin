"""
Pagination schema contract tests.

分页响应统一暴露规范字段 list/total；旧版 results/count 过渡访问器已退场。
"""

from app.schemas.base import PageResult
from app.schemas.system import (
    NoticeAdminPageResult,
    NoticeMyPageOut,
    NoticeMyPageResult,
    NoticePageOut,
    OperationLogOut,
    OperationLogPageResult,
)


class TestPaginationSchemaContract:
    """确保所有分页 Schema 只暴露 list/total，不再暴露旧兼容属性。"""

    def test_page_result_exposes_standard_fields_only(self):
        result = PageResult.create(total=3, page=1, page_size=10, results=[1, 2, 3])

        assert result.list == [1, 2, 3]
        assert result.total == 3
        assert not hasattr(result, "results")
        assert not hasattr(result, "count")

        payload = result.model_dump(by_alias=True)
        assert payload["list"] == [1, 2, 3]
        assert payload["total"] == 3
        assert "results" not in payload
        assert "count" not in payload

    def test_notice_page_results_expose_standard_fields_only(self):
        admin_item = NoticePageOut(id=1, title="系统通知")
        my_item = NoticeMyPageOut(id=2, title="我的通知", is_read=1)

        admin_page = NoticeAdminPageResult(list=[admin_item], total=1)
        my_page = NoticeMyPageResult(list=[my_item], total=1)

        assert admin_page.list == [admin_item]
        assert admin_page.total == 1
        assert not hasattr(admin_page, "results")
        assert not hasattr(admin_page, "count")

        assert my_page.list == [my_item]
        assert my_page.total == 1
        assert not hasattr(my_page, "results")
        assert not hasattr(my_page, "count")

    def test_operation_log_page_result_exposes_standard_fields_only(self):
        log_item = OperationLogOut(
            id=1,
            created_at="2024-01-01T00:00:00Z",
            updated_at="2024-01-01T00:00:00Z",
        )
        page = OperationLogPageResult(list=[log_item], total=1)

        assert page.list == [log_item]
        assert page.total == 1
        assert not hasattr(page, "results")
        assert not hasattr(page, "count")
