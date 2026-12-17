//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func insertNoticeRow(
	t *testing.T,
	pool *pgxpool.Pool,
	title, content string,
	targetType int32,
	targetUserIDs []int32,
	publisherID int32,
	publisherName string,
	publishStatus int32,
) int32 {
	t.Helper()
	if targetUserIDs == nil {
		targetUserIDs = []int32{}
	}
	encoded, err := json.Marshal(targetUserIDs)
	if err != nil {
		t.Fatalf("marshal target ids: %v", err)
	}
	var publishTime any
	if publishStatus == 1 {
		publishTime = time.Now().UTC()
	}
	return queryScalarInt32(
		t,
		pool,
		`INSERT INTO system_notices (
			title, content, type, level, target_type, target_user_ids,
			publisher_id, publisher_name, publish_status, publish_time
		) VALUES ($1,$2,0,'L',$3,$4,$5,$6,$7,$8) RETURNING id`,
		title, content, targetType, encoded, publisherID, publisherName, publishStatus,
		publishTime,
	)
}

func TestNoticesPersonalFlowDetailsAndReadAll(t *testing.T) {
	env := newPhase3aEnvironment(t)
	visitorID := queryScalarInt32(t, env.pool, `SELECT id FROM system_users WHERE username = 'visitor'`)
	visitorToken := env.loginToken(t, "visitor", "123456")

	createNotice := func(payload map[string]any) map[string]any {
		response := env.request(t, http.MethodPost, "/api/v1/system/notices", env.adminToken, payload)
		return decodeEnvelopeData[map[string]any](t, response)
	}
	publish := func(id int32) {
		requireSuccessEnvelope(t, env.request(
			t,
			http.MethodPut,
			fmt.Sprintf("/api/v1/system/notices/%d/publish", id),
			env.adminToken,
			nil,
		))
	}

	visibleTargeted := createNotice(map[string]any{
		"title": "个人定向通知", "content": "定向正文", "type": 1, "level": "H",
		"targetType": 2, "targetUserIds": []int32{visitorID},
	})
	assertJSONKeys(t, visibleTargeted,
		"id", "title", "content", "type", "level", "targetType", "targetUserIds",
		"publisherId", "publisherName", "publishStatus", "createTime", "updateTime",
		"publishTime", "revokeTime",
	)
	if visibleTargeted["content"] != "定向正文" || visibleTargeted["publishStatus"].(float64) != 0 {
		t.Fatalf("unexpected create response: %#v", visibleTargeted)
	}
	createdTargets := visibleTargeted["targetUserIds"].([]any)
	if len(createdTargets) != 1 || int32(createdTargets[0].(float64)) != visitorID {
		t.Fatalf("superuser create targets = %#v", visibleTargeted["targetUserIds"])
	}
	visibleTargetedID := int32(visibleTargeted["id"].(float64))
	publish(visibleTargetedID)

	visibleAll := createNotice(map[string]any{
		"title": "全员通知", "content": "全员正文", "targetType": 1,
	})
	visibleAllID := int32(visibleAll["id"].(float64))
	publish(visibleAllID)

	otherTargeted := createNotice(map[string]any{
		"title": "他人定向通知", "content": "他人正文", "targetType": 2,
		"targetUserIds": []int32{env.adminID},
	})
	otherTargetedID := int32(otherTargeted["id"].(float64))
	publish(otherTargetedID)

	draft := createNotice(map[string]any{
		"title": "草稿通知", "content": "草稿正文", "targetType": 1,
	})
	draftID := int32(draft["id"].(float64))
	revoked := createNotice(map[string]any{
		"title": "撤回通知", "content": "撤回正文", "targetType": 1,
	})
	revokedID := int32(revoked["id"].(float64))
	publish(revokedID)
	requireSuccessEnvelope(t, env.request(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/notices/%d/revoke", revokedID),
		env.adminToken,
		nil,
	))

	myPage := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/my-page/",
		visitorToken,
		nil,
	))
	if myPage["total"].(float64) != 2 || len(myPage["list"].([]any)) != 2 {
		t.Fatalf("visitor my-page = %#v", myPage)
	}
	myIDs := make(map[int32]struct{})
	for _, raw := range myPage["list"].([]any) {
		item := raw.(map[string]any)
		assertJSONKeys(t, item,
			"id", "title", "content", "type", "level", "targetType", "targetUserIds",
			"publisherId", "publisherName", "publishStatus", "createTime", "updateTime",
			"publishTime", "revokeTime", "isRead",
		)
		if len(item["targetUserIds"].([]any)) != 0 {
			t.Fatalf("visitor my-page targetUserIds should be masked to []: %#v", item)
		}
		if item["isRead"].(float64) != 0 {
			t.Fatalf("initial isRead should be 0: %#v", item)
		}
		myIDs[int32(item["id"].(float64))] = struct{}{}
	}
	if _, ok := myIDs[visibleTargetedID]; !ok {
		t.Fatalf("missing targeted notice: %#v", myIDs)
	}
	if _, ok := myIDs[visibleAllID]; !ok {
		t.Fatalf("missing all notice: %#v", myIDs)
	}
	titleFiltered := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/my-page/?title="+urlQueryEscape("全员"),
		visitorToken,
		nil,
	))
	if titleFiltered["total"].(float64) != 1 {
		t.Fatalf("my-page title filter = %#v", titleFiltered)
	}
	requireErrorEnvelope(t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/my-page/?isRead=2",
		visitorToken,
		nil,
	), http.StatusBadRequest, 400)

	for _, hiddenID := range []int32{otherTargetedID, draftID, revokedID, 999999} {
		requireErrorEnvelope(t, env.request(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/system/notices/%d/detail", hiddenID),
			visitorToken,
			nil,
		), http.StatusNotFound, 404)
	}

	detail := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/notices/%d/detail", visibleTargetedID),
		visitorToken,
		nil,
	))
	assertJSONKeys(t, detail,
		"id", "title", "content", "type", "level", "publisherName", "publishTime", "publishStatus",
	)
	if detail["content"] != "定向正文" || detail["title"] != "个人定向通知" {
		t.Fatalf("detail = %#v", detail)
	}
	// 重复查看保持已读幂等
	requireSuccessEnvelope(t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/notices/%d/detail", visibleTargetedID),
		visitorToken,
		nil,
	))
	if queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_notice_reads WHERE notice_id = $1 AND user_id = $2`,
		visibleTargetedID, visitorID,
	) != 1 {
		t.Fatal("detail read must be idempotent")
	}
	readPage := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/my-page/?isRead=1",
		visitorToken,
		nil,
	))
	if readPage["total"].(float64) != 1 ||
		int32(readPage["list"].([]any)[0].(map[string]any)["id"].(float64)) != visibleTargetedID {
		t.Fatalf("isRead=1 page = %#v", readPage)
	}

	readAllResponse := env.request(t, http.MethodPut, "/api/v1/system/notices/read-all", visitorToken, nil)
	requireSuccessEnvelope(t, readAllResponse)
	if readAllResponse.Envelope.Message != "操作成功" {
		t.Fatalf("read-all message = %q", readAllResponse.Envelope.Message)
	}
	if queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_notice_reads WHERE user_id = $1`,
		visitorID,
	) != 2 {
		t.Fatal("read-all should mark only visible published notices")
	}
	requireSuccessEnvelope(t, env.request(t, http.MethodPut, "/api/v1/system/notices/read-all", visitorToken, nil))
	if queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_notice_reads WHERE user_id = $1`,
		visitorID,
	) != 2 {
		t.Fatal("read-all must be idempotent")
	}

	adminPage := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/page?pageNum=1&pageSize=10",
		env.adminToken,
		nil,
	))
	if adminPage["total"].(float64) != 5 {
		t.Fatalf("admin notice page total = %v", adminPage["total"])
	}
	for _, raw := range adminPage["list"].([]any) {
		item := raw.(map[string]any)
		assertJSONKeys(t, item,
			"id", "title", "content", "type", "level", "targetType", "targetUserIds",
			"publisherId", "publisherName", "publishStatus", "createTime", "updateTime",
			"publishTime", "revokeTime",
		)
	}
	publishedPage := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/page?publishStatus=1",
		env.adminToken,
		nil,
	))
	if publishedPage["total"].(float64) != 3 {
		t.Fatalf("publishStatus filter = %#v", publishedPage)
	}
}

func urlQueryEscape(value string) string {
	return url.QueryEscape(value)
}

func TestNoticesFieldPermissionsAndTargetWrites(t *testing.T) {
	env := newPhase3aEnvironment(t)
	_, _, operatorToken := env.createOperator(
		t,
		"notice_basic_operator",
		[]string{"system:notices:query", "system:notices:add", "system:notices:edit"},
		systemDataScopeAll(),
		nil,
		nil,
	)
	created := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices",
		operatorToken,
		map[string]any{"title": "无原文权限通知", "content": "敏感正文", "targetType": 1},
	))
	if created["content"] != "[已脱敏]" || len(created["targetUserIds"].([]any)) != 0 {
		t.Fatalf("operator create response should mask content/targets: %#v", created)
	}
	noticeID := int32(created["id"].(float64))
	if queryScalarText(t, env.pool, `SELECT content FROM system_notices WHERE id = $1`, noticeID) != "敏感正文" {
		t.Fatal("notice content should persist raw")
	}
	filtered := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/notices/page?title="+urlQueryEscape("无原文权限通知"),
		operatorToken,
		nil,
	))
	if filtered["list"].([]any)[0].(map[string]any)["content"] != "[已脱敏]" {
		t.Fatalf("operator page content = %#v", filtered)
	}
	form := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/notices/%d/form", noticeID),
		operatorToken,
		nil,
	))
	assertJSONKeys(t, form, "id", "title", "content", "type", "level", "targetType", "targetUserIds")
	if form["content"] != "[已脱敏]" || len(form["targetUserIds"].([]any)) != 0 {
		t.Fatalf("operator form = %#v", form)
	}

	for _, payload := range []map[string]any{
		{"title": "越权目标", "content": "正文", "targetType": 2, "targetUserIds": []int32{env.adminID}},
		{"title": "越权目标二", "content": "正文", "targetType": 1, "targetUserIds": []int32{env.adminID}},
	} {
		response := env.request(t, http.MethodPost, "/api/v1/system/notices", operatorToken, payload)
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
		if !strings.Contains(response.Envelope.Message, "通知目标字段写入权限") {
			t.Fatalf("unexpected target write error: %s", response.Envelope.Message)
		}
	}
	emptyTargetResponse := env.request(t, http.MethodPost, "/api/v1/system/notices", operatorToken, map[string]any{
		"title": "指定目标为空", "content": "正文", "targetType": 2, "targetUserIds": []int32{},
	})
	requireErrorEnvelope(t, emptyTargetResponse, http.StatusBadRequest, 400)

	updateResponse := env.request(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/notices/%d", noticeID),
		operatorToken,
		map[string]any{"title": "更新后的标题"},
	)
	updated := decodeEnvelopeData[map[string]any](t, updateResponse)
	if updated["title"] != "更新后的标题" || updated["content"] != "[已脱敏]" {
		t.Fatalf("operator update response = %#v", updated)
	}

	_, _, contentPlainToken := env.createOperator(
		t,
		"notice_content_plain",
		[]string{"system:notices:query", "system:notices:add", "system:notices:content:plain"},
		systemDataScopeAll(),
		nil,
		nil,
	)
	contentPlain := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices/",
		contentPlainToken,
		map[string]any{"title": "正文原文权限", "content": "原文正文", "targetType": 1},
	))
	if contentPlain["content"] != "原文正文" || len(contentPlain["targetUserIds"].([]any)) != 0 {
		t.Fatalf("content plain create = %#v", contentPlain)
	}
	_, _, targetWriteToken := env.createOperator(
		t,
		"notice_target_write",
		[]string{
			"system:notices:query", "system:notices:add",
			"system:notices:target:write", "system:notices:target:plain",
		},
		systemDataScopeAll(),
		nil,
		nil,
	)
	targetCreated := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices",
		targetWriteToken,
		map[string]any{
			"title": "目标写入通知", "content": "目标正文", "targetType": 2,
			"targetUserIds": []int32{env.adminID},
		},
	))
	if targetCreated["content"] != "[已脱敏]" {
		t.Fatalf("target writer without content plain should see masked content: %#v", targetCreated)
	}
	targets := targetCreated["targetUserIds"].([]any)
	if len(targets) != 1 || int32(targets[0].(float64)) != env.adminID {
		t.Fatalf("target plain should see raw target ids: %#v", targetCreated)
	}
	targetCreatedID := int32(targetCreated["id"].(float64))
	adminForm := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/notices/%d/form", targetCreatedID),
		env.adminToken,
		nil,
	))
	if adminForm["content"] != "目标正文" || len(adminForm["targetUserIds"].([]any)) != 1 {
		t.Fatalf("superuser form = %#v", adminForm)
	}
}

func TestNoticesPublisherDataScopeFiveLevels(t *testing.T) {
	env := newPhase3aEnvironment(t)
	deptRoot := insertPhase2Dept(t, env.pool, "通知树根部门", nil)
	deptChild := insertPhase2Dept(t, env.pool, "通知树子部门", &deptRoot)
	deptGrand := insertPhase2Dept(t, env.pool, "通知树孙部门", &deptChild)
	deptOther := insertPhase2Dept(t, env.pool, "通知其他部门", nil)
	deptCustom := insertPhase2Dept(t, env.pool, "通知自定义部门", nil)
	publisherRoot := insertPhase2User(t, env.pool, "notice_pub_root", "", "发布根", &deptRoot, 1, false)
	publisherChild := insertPhase2User(t, env.pool, "notice_pub_child", "", "发布子", &deptChild, 1, false)
	publisherGrand := insertPhase2User(t, env.pool, "notice_pub_grand", "", "发布孙", &deptGrand, 1, false)
	publisherOther := insertPhase2User(t, env.pool, "notice_pub_other", "", "发布他", &deptOther, 1, false)
	publisherCustom := insertPhase2User(t, env.pool, "notice_pub_custom", "", "发布自定义", &deptCustom, 1, false)

	opSelfID, _, opSelfToken := env.createOperator(
		t, "notice_op_self", []string{"system:notices:query"}, systemDataScopeSelf(), nil, &deptChild,
	)
	_, _, opDeptToken := env.createOperator(
		t, "notice_op_dept", []string{"system:notices:query"}, systemDataScopeDept(), nil, &deptRoot,
	)
	_, _, opTreeToken := env.createOperator(
		t, "notice_op_tree", []string{"system:notices:query"}, systemDataScopeDeptChildren(), nil, &deptChild,
	)
	_, _, opCustomToken := env.createOperator(
		t, "notice_op_custom", []string{"system:notices:query"}, systemDataScopeCustom(),
		[]int32{deptGrand, deptOther}, &deptRoot,
	)
	_, _, opAllToken := env.createOperator(
		t, "notice_op_all", []string{"system:notices:query"}, systemDataScopeAll(), nil, &deptOther,
	)
	noticeRoot := insertNoticeRow(t, env.pool, "根发布通知", "正文", 1, nil, publisherRoot, "发布根", 0)
	noticeChild := insertNoticeRow(t, env.pool, "子发布通知", "正文", 1, nil, publisherChild, "发布子", 0)
	noticeGrand := insertNoticeRow(t, env.pool, "孙发布通知", "正文", 1, nil, publisherGrand, "发布孙", 0)
	noticeOther := insertNoticeRow(t, env.pool, "他发布通知", "正文", 1, nil, publisherOther, "发布他", 0)
	noticeCustom := insertNoticeRow(t, env.pool, "自定义发布通知", "正文", 1, nil, publisherCustom, "发布自定义", 0)
	noticeSelf := insertNoticeRow(t, env.pool, "本人发布通知", "正文", 1, nil, opSelfID, "通知操作员", 0)

	visibleIDs := func(token string) map[int32]struct{} {
		page := decodeEnvelopeData[map[string]any](t, env.request(
			t,
			http.MethodGet,
			"/api/v1/system/notices/page?pageNum=1&pageSize=100",
			token,
			nil,
		))
		result := make(map[int32]struct{})
		for _, raw := range page["list"].([]any) {
			result[int32(raw.(map[string]any)["id"].(float64))] = struct{}{}
		}
		return result
	}
	assertNoticeIDs := func(name string, got map[int32]struct{}, want ...int32) {
		t.Helper()
		expected := make(map[int32]struct{}, len(want))
		for _, id := range want {
			expected[id] = struct{}{}
		}
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s visible notices = %#v, want %#v", name, got, expected)
		}
	}
	assertNoticeIDs("ALL", visibleIDs(opAllToken),
		noticeRoot, noticeChild, noticeGrand, noticeOther, noticeCustom, noticeSelf)
	assertNoticeIDs("SELF", visibleIDs(opSelfToken), noticeSelf)
	assertNoticeIDs("DEPT", visibleIDs(opDeptToken), noticeRoot)
	assertNoticeIDs("DEPT_AND_CHILDREN", visibleIDs(opTreeToken), noticeChild, noticeGrand, noticeSelf)
	assertNoticeIDs("CUSTOM", visibleIDs(opCustomToken), noticeGrand, noticeOther)

	// 管理端表单、更新、发布、撤回与删除均按 publisher_id 数据范围限制
	scopedID, _, scopedToken := env.createOperator(
		t,
		"notice_scope_actions",
		[]string{
			"system:notices:query", "system:notices:edit", "system:notices:delete",
			"system:notices:publish", "system:notices:revoke",
		},
		systemDataScopeDept(),
		nil,
		&deptRoot,
	)
	visibleNotice := insertNoticeRow(t, env.pool, "可见范围通知", "正文", 1, nil, scopedID, "范围操作员", 0)
	hiddenNotice := insertNoticeRow(t, env.pool, "隐藏范围通知", "正文", 1, nil, publisherOther, "发布他", 0)
	requireSuccessEnvelope(t, env.request(
		t, http.MethodGet, fmt.Sprintf("/api/v1/system/notices/%d/form", visibleNotice), scopedToken, nil,
	))
	requireErrorEnvelope(t, env.request(
		t, http.MethodGet, fmt.Sprintf("/api/v1/system/notices/%d/form", hiddenNotice), scopedToken, nil,
	), http.StatusNotFound, 404)
	requireSuccessEnvelope(t, env.request(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/notices/%d", visibleNotice),
		scopedToken,
		map[string]any{"title": "可见范围更新"},
	))
	for _, requestSpec := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d", hiddenNotice), map[string]any{"title": "越权"}},
		{http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/publish", hiddenNotice), nil},
		{http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/revoke", hiddenNotice), nil},
		{http.MethodDelete, fmt.Sprintf("/api/v1/system/notices/%d", hiddenNotice), nil},
		{http.MethodDelete, "/api/v1/system/notices/", map[string]any{"ids": []int32{visibleNotice, hiddenNotice}}},
	} {
		requireErrorEnvelope(
			t,
			env.request(t, requestSpec.method, requestSpec.path, scopedToken, requestSpec.body),
			http.StatusNotFound,
			404,
		)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_notices WHERE id = ANY($1::int[])`, []int32{visibleNotice, hiddenNotice}) != 2 {
		t.Fatal("scope preflight failure must not delete notices")
	}
	// 发布与撤回在范围内生效
	requireSuccessEnvelope(t, env.request(
		t, http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/publish", visibleNotice), scopedToken, nil,
	))
	if queryScalarInt32(t, env.pool, `SELECT publish_status FROM system_notices WHERE id = $1`, visibleNotice) != 1 {
		t.Fatal("publish notice did not update status")
	}
	requireSuccessEnvelope(t, env.request(
		t, http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/revoke", visibleNotice), scopedToken, nil,
	))
	if queryScalarInt32(t, env.pool, `SELECT publish_status FROM system_notices WHERE id = $1`, visibleNotice) != -1 {
		t.Fatal("revoke notice did not update status")
	}
	// 已发布通知不可编辑
	publishedNotice := insertNoticeRow(t, env.pool, "已发布范围通知", "正文", 1, nil, scopedID, "范围操作员", 1)
	requireErrorEnvelope(t, env.request(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/notices/%d", publishedNotice),
		scopedToken,
		map[string]any{"title": "不能编辑"},
	), http.StatusBadRequest, 400)
}

func TestNoticesBatchDeleteRetryAndScopeBlind(t *testing.T) {
	env := newPhase3aEnvironment(t)
	createNotice := func(title string) int32 {
		data := decodeEnvelopeData[map[string]any](t, env.request(
			t,
			http.MethodPost,
			"/api/v1/system/notices/",
			env.adminToken,
			map[string]any{"title": title, "content": "正文", "targetType": 1},
		))
		return int32(data["id"].(float64))
	}
	draftID := createNotice("批删草稿")
	publishedID := createNotice("批删已发布")
	revokedID := createNotice("批删已撤回")
	requireSuccessEnvelope(t, env.request(
		t, http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/publish", publishedID), env.adminToken, nil,
	))
	requireSuccessEnvelope(t, env.request(
		t, http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/publish", revokedID), env.adminToken, nil,
	))
	requireSuccessEnvelope(t, env.request(
		t, http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/revoke", revokedID), env.adminToken, nil,
	))

	// 整批预检：任一不存在整批拒绝
	preflightDraft := createNotice("预检草稿")
	requireErrorEnvelope(t, env.request(
		t,
		http.MethodDelete,
		"/api/v1/system/notices/",
		env.adminToken,
		map[string]any{"ids": []int32{preflightDraft, 999999}},
	), http.StatusNotFound, 404)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_notices WHERE id = $1`, preflightDraft) != 1 {
		t.Fatal("preflight failure must not delete notice")
	}

	deleteResponse := env.request(
		t,
		http.MethodDelete,
		"/api/v1/system/notices/",
		env.adminToken,
		map[string]any{"ids": []int32{draftID, publishedID, revokedID, draftID}},
	)
	deleteResult := decodeEnvelopeData[map[string]any](t, deleteResponse)
	assertJSONKeys(t, deleteResult,
		"status", "totalCount", "successCount", "failedCount", "processedCount",
		"successItems", "failures",
	)
	if deleteResult["status"] != "partial_failed" || deleteResult["totalCount"].(float64) != 3 ||
		deleteResult["successCount"].(float64) != 2 || deleteResult["failedCount"].(float64) != 1 ||
		deleteResult["processedCount"].(float64) != 3 {
		t.Fatalf("batch delete result = %#v", deleteResult)
	}
	failure := deleteResult["failures"].([]any)[0].(map[string]any)
	if failure["objectId"] != fmt.Sprintf("%d", publishedID) ||
		failure["errorCode"] != "PUBLISHED_OBJECT" || failure["retryable"] != true ||
		failure["objectName"] != "批删已发布" {
		t.Fatalf("published failure = %#v", failure)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_notices WHERE id = ANY($1::int[])`, []int32{draftID, publishedID, revokedID}) != 1 {
		t.Fatal("unexpected notices after batch delete")
	}

	// 旧逗号路径兼容
	legacyTarget := createNotice("旧路径草稿")
	legacyResponse := env.request(
		t,
		http.MethodDelete,
		fmt.Sprintf("/api/v1/system/notices/%d,%d", legacyTarget, legacyTarget),
		env.adminToken,
		nil,
	)
	legacyResult := decodeEnvelopeData[map[string]any](t, legacyResponse)
	if legacyResult["status"] != "succeeded" || legacyResult["totalCount"].(float64) != 1 ||
		legacyResult["successCount"].(float64) != 1 {
		t.Fatalf("legacy delete result = %#v", legacyResult)
	}
	requireErrorEnvelope(t, env.request(
		t, http.MethodDelete, "/api/v1/system/notices/0", env.adminToken, nil,
	), http.StatusBadRequest, 400)

	// 重试：已发布仍失败，撤回后重试成功
	retryPublished := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices/batch-delete/retry/",
		env.adminToken,
		map[string]any{"ids": []int32{publishedID}},
	))
	retryFailure := retryPublished["failures"].([]any)[0].(map[string]any)
	if retryFailure["errorCode"] != "PUBLISHED_OBJECT" || retryFailure["retryable"] != true {
		t.Fatalf("published retry failure = %#v", retryFailure)
	}
	requireSuccessEnvelope(t, env.request(
		t, http.MethodPut, fmt.Sprintf("/api/v1/system/notices/%d/revoke", publishedID), env.adminToken, nil,
	))
	retrySuccess := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices/batch-delete/retry/",
		env.adminToken,
		map[string]any{"ids": []int32{publishedID}},
	))
	if retrySuccess["status"] != "succeeded" || retrySuccess["successCount"].(float64) != 1 ||
		retrySuccess["successItems"].([]any)[0].(map[string]any)["objectName"] != "批删已发布" {
		t.Fatalf("retry success = %#v", retrySuccess)
	}

	// 范围盲重试：受限操作者隐藏与不存在 ID 返回一致的 NOT_FOUND 且无对象名
	visibleDept := insertPhase2Dept(t, env.pool, "通知批删可见部门", nil)
	operatorID, _, operatorToken := env.createOperator(
		t,
		"notice_batch_scoped",
		[]string{"system:notices:query", "system:notices:delete"},
		systemDataScopeDept(),
		nil,
		&visibleDept,
	)
	visibleDraft := insertNoticeRow(t, env.pool, "可见批删草稿", "正文", 1, nil, operatorID, "范围操作员", 0)
	hiddenDraft := insertNoticeRow(t, env.pool, "隐藏批删草稿", "正文", 1, nil, env.adminID, "管理员", 0)
	restrictedRetry := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices/batch-delete/retry/",
		operatorToken,
		map[string]any{"ids": []int32{hiddenDraft, 999999, visibleDraft}},
	))
	if restrictedRetry["status"] != "partial_failed" || restrictedRetry["successCount"].(float64) != 1 ||
		restrictedRetry["failedCount"].(float64) != 2 {
		t.Fatalf("restricted retry = %#v", restrictedRetry)
	}
	failures := restrictedRetry["failures"].([]any)
	hiddenFailure := failures[0].(map[string]any)
	missingFailure := failures[1].(map[string]any)
	for _, item := range []map[string]any{hiddenFailure, missingFailure} {
		if item["errorCode"] != "NOT_FOUND" || item["message"] != "通知不存在" ||
			item["objectName"] != "" || item["retryable"] != false {
			t.Fatalf("unexpected scope-blind retry failure: %#v", item)
		}
	}
	if hiddenFailure["objectId"] != fmt.Sprintf("%d", hiddenDraft) ||
		missingFailure["objectId"] != "999999" {
		t.Fatalf("retry object ids = %#v", failures)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_notices WHERE id = $1`, hiddenDraft) != 1 {
		t.Fatal("hidden notice must remain")
	}
	// 全量可见重试已删除返回 ALREADY_DELETED 且对象名为空
	alreadyDeleted := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodPost,
		"/api/v1/system/notices/batch-delete/retry/",
		env.adminToken,
		map[string]any{"ids": []int32{visibleDraft}},
	))
	alreadyFailure := alreadyDeleted["failures"].([]any)[0].(map[string]any)
	if alreadyFailure["errorCode"] != "ALREADY_DELETED" || alreadyFailure["message"] != "通知已不存在" ||
		alreadyFailure["objectName"] != "" || alreadyFailure["retryable"] != false {
		t.Fatalf("full-scope retry failure = %#v", alreadyFailure)
	}
}

func TestNoticesUpdateTargetValidationAndTargetIDDeduplication(t *testing.T) {
	env := newPhase3aEnvironment(t)
	visitorID := queryScalarInt32(t, env.pool, `SELECT id FROM system_users WHERE username = 'visitor'`)

	createNotice := func(payload map[string]any) integrationHTTPResponse {
		return env.request(t, http.MethodPost, "/api/v1/system/notices", env.adminToken, payload)
	}
	allDraft := decodeEnvelopeData[map[string]any](t, createNotice(map[string]any{
		"title": "全体草稿", "content": "正文", "targetType": 1,
	}))
	allDraftID := int32(allDraft["id"].(float64))
	toTargeted := env.request(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/notices/%d", allDraftID),
		env.adminToken,
		map[string]any{"targetType": 2},
	)
	requireErrorEnvelope(t, toTargeted, http.StatusBadRequest, 400)
	if toTargeted.Envelope.Message != "目标类型为指定时，必须选择目标用户" {
		t.Fatalf("unexpected update target error: %s", toTargeted.Envelope.Message)
	}
	if queryScalarInt32(t, env.pool, `SELECT target_type FROM system_notices WHERE id = $1`, allDraftID) != 1 ||
		queryScalarText(t, env.pool, `SELECT target_user_ids::text FROM system_notices WHERE id = $1`, allDraftID) != "[]" {
		t.Fatal("invalid targetType update must not mutate stored notice")
	}

	targetedDraft := decodeEnvelopeData[map[string]any](t, createNotice(map[string]any{
		"title": "定向草稿", "content": "正文", "targetType": 2, "targetUserIds": []int32{visitorID},
	}))
	targetedID := int32(targetedDraft["id"].(float64))
	clearTargets := env.request(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/notices/%d", targetedID),
		env.adminToken,
		map[string]any{"targetType": 2, "targetUserIds": []int32{}},
	)
	requireErrorEnvelope(t, clearTargets, http.StatusBadRequest, 400)
	if clearTargets.Envelope.Message != "目标类型为指定时，必须选择目标用户" {
		t.Fatalf("unexpected clear target error: %s", clearTargets.Envelope.Message)
	}
	if queryScalarInt32(t, env.pool, `SELECT target_type FROM system_notices WHERE id = $1`, targetedID) != 2 ||
		queryScalarText(t, env.pool, `SELECT target_user_ids::text FROM system_notices WHERE id = $1`, targetedID) != fmt.Sprintf("[%d]", visitorID) {
		t.Fatal("clearing target ids must preserve stored notice values")
	}

	for _, payload := range []map[string]any{
		{"title": "非法目标零", "content": "正文", "targetType": 2, "targetUserIds": []int32{0}},
		{"title": "非法目标负数", "content": "正文", "targetType": 2, "targetUserIds": []int32{-1}},
		{"title": "非法目标混合", "content": "正文", "targetType": 2, "targetUserIds": []int32{1, 0, 2}},
		{"title": "非法单值零", "content": "正文", "targetType": 2, "targetUserIds": 0},
		{"title": "非法单值负数", "content": "正文", "targetType": 2, "targetUserIds": -1},
	} {
		response := createNotice(payload)
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
		if response.Envelope.Message != "目标用户 ID 必须为正整数" {
			t.Fatalf("unexpected target id validation message: %s", response.Envelope.Message)
		}
	}
	duplicated := decodeEnvelopeData[map[string]any](t, createNotice(map[string]any{
		"title": "重复目标去重", "content": "正文", "targetType": 2,
		"targetUserIds": []int32{visitorID, visitorID},
	}))
	targets := duplicated["targetUserIds"].([]any)
	if len(targets) != 1 || int32(targets[0].(float64)) != visitorID {
		t.Fatalf("duplicate target ids not deduplicated: %#v", duplicated["targetUserIds"])
	}
	duplicatedID := int32(duplicated["id"].(float64))
	if queryScalarText(t, env.pool, `SELECT target_user_ids::text FROM system_notices WHERE id = $1`, duplicatedID) != fmt.Sprintf("[%d]", visitorID) {
		t.Fatal("deduplicated target ids not persisted")
	}
}
