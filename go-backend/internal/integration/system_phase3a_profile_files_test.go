//go:build integration

package integration

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"golang.org/x/image/bmp"
)

const integrationWebPBase64 = "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoCAAIAAUAmJaACdLoB+AADsAD+8ut//NgVzXPv9//S4P0uD9Lg/9KQAAA="

func testImageBytes(t *testing.T, format string, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 210, G: 40, B: 50, A: 255})
		}
	}
	var buffer bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&buffer, img)
	case "jpeg":
		err = jpeg.Encode(&buffer, img, nil)
	case "gif":
		err = gif.Encode(&buffer, img, nil)
	case "bmp":
		err = bmp.Encode(&buffer, img)
	default:
		t.Fatalf("unsupported format %s", format)
	}
	if err != nil {
		t.Fatalf("encode image: %v", err)
	}
	return buffer.Bytes()
}

func testAnimatedGIFBytes(t *testing.T, width, height, frames int) []byte {
	t.Helper()
	animation := &gif.GIF{}
	for index := 0; index < frames; index++ {
		animation.Image = append(animation.Image, image.NewPaletted(
			image.Rect(0, 0, width, height),
			[]color.Color{color.RGBA{R: 200, G: 30, B: 40, A: 255}, color.White},
		))
		animation.Delay = append(animation.Delay, 1)
	}
	var buffer bytes.Buffer
	if err := gif.EncodeAll(&buffer, animation); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buffer.Bytes()
}

func testSyntheticGIF(width, height, frames int) []byte {
	var buffer bytes.Buffer
	buffer.WriteString("GIF89a")
	buffer.Write([]byte{
		byte(width), byte(width >> 8),
		byte(height), byte(height >> 8),
		0, 0, 0,
	})
	for index := 0; index < frames; index++ {
		buffer.WriteByte(0x2C)
		buffer.Write([]byte{
			0, 0, 0, 0,
			byte(width), byte(width >> 8),
			byte(height), byte(height >> 8),
			0,
		})
		buffer.Write([]byte{2, 1, 0, 0})
	}
	buffer.WriteByte(0x3B)
	return buffer.Bytes()
}

func TestProfilePasswordAndAvatarLifecycle(t *testing.T) {
	env := newPhase3aEnvironment(t)
	rootDeptID := queryScalarInt32(t, env.pool, `SELECT id FROM system_departments WHERE parent_id IS NULL ORDER BY id LIMIT 1`)
	userID := insertPhase2User(t, env.pool, "profile_user", "Initial Profile 2026", "资料用户", &rootDeptID, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET email = 'profile@example.com', mobile = '13800138001' WHERE id = $1`, userID)
	token := env.loginToken(t, "profile_user", "Initial Profile 2026")

	profile := decodeEnvelopeData[map[string]any](t, env.request(
		t, http.MethodGet, "/api/v1/information/profile/", token, nil,
	))
	assertJSONKeys(t, profile,
		"avatar", "createdAt", "deptId", "deptName", "email", "gender", "id",
		"isActive", "mobile", "name", "permissions", "perms", "roleNames",
		"roles", "updatedAt", "username",
	)
	if profile["email"] != "profile@example.com" || profile["mobile"] != "13800138001" ||
		profile["avatar"] != "/media/avatar/default.png" || profile["deptName"] != "总部" ||
		profile["username"] != "profile_user" {
		t.Fatalf("unexpected profile: %#v", profile)
	}
	requireErrorEnvelope(t, env.request(
		t, http.MethodGet, "/api/v1/information/profile/", "", nil,
	), http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid)
	policy := decodeEnvelopeData[map[string]any](t, env.request(
		t, http.MethodGet, "/api/v1/information/password-policy", token, nil,
	))
	assertJSONKeys(t, policy, "minLength", "maxLength")
	if policy["minLength"].(float64) != 15 || policy["maxLength"].(float64) != 128 {
		t.Fatalf("password policy = %#v", policy)
	}

	updateResponse := env.request(
		t,
		http.MethodPut,
		"/api/v1/information/profile/",
		token,
		map[string]any{
			"name": "资料更新", "email": "updated@example.com",
			"mobile": "13800138002", "gender": 2,
		},
	)
	updated := decodeEnvelopeData[map[string]any](t, updateResponse)
	assertJSONKeys(t, updated,
		"avatar", "createdAt", "deptId", "deptName", "email", "gender", "id",
		"isActive", "mobile", "name", "perms", "roleNames", "roles", "updatedAt", "username",
	)
	if updated["email"] != "updated@example.com" || updated["mobile"] != "13800138002" ||
		updated["name"] != "资料更新" || updated["gender"].(float64) != 2 {
		t.Fatalf("updated profile = %#v", updated)
	}
	if queryScalarText(t, env.pool, `SELECT email FROM system_users WHERE id = $1`, userID) != "updated@example.com" ||
		queryScalarText(t, env.pool, `SELECT mobile FROM system_users WHERE id = $1`, userID) != "13800138002" ||
		queryScalarText(t, env.pool, `SELECT name_pinyin FROM system_users WHERE id = $1`, userID) == "" ||
		queryScalarText(t, env.pool, `SELECT name_pinyin_initials FROM system_users WHERE id = $1`, userID) == "" {
		t.Fatal("profile update did not persist raw fields and pinyin")
	}
	for _, invalidGender := range []int{-1, 99} {
		response := env.request(
			t,
			http.MethodPut,
			"/api/v1/information/profile/",
			token,
			map[string]any{"gender": invalidGender, "name": "非法性别不应写入"},
		)
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	}
	if queryScalarInt32(t, env.pool, `SELECT gender FROM system_users WHERE id = $1`, userID) != 2 ||
		queryScalarText(t, env.pool, `SELECT name FROM system_users WHERE id = $1`, userID) != "资料更新" {
		t.Fatal("invalid gender update must not modify profile")
	}
	otherUser := insertPhase2User(t, env.pool, "profile_mobile_taken", "", "占用手机号", &rootDeptID, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET mobile = '13800138003' WHERE id = $1`, otherUser)
	duplicateMobile := env.request(
		t,
		http.MethodPut,
		"/api/v1/information/profile/",
		token,
		map[string]any{"mobile": "13800138003"},
	)
	requireErrorEnvelope(t, duplicateMobile, http.StatusBadRequest, 400)
	if duplicateMobile.Envelope.Message != "手机号已存在" {
		t.Fatalf("duplicate mobile message = %q", duplicateMobile.Envelope.Message)
	}
	requireSuccessEnvelope(t, env.request(
		t,
		http.MethodPut,
		"/api/v1/information/profile/",
		token,
		map[string]any{"mobile": "13800138002"},
	))

	// 修改密码校验与响应不回显密码
	wrongOld := env.request(
		t, http.MethodPut, "/api/v1/information/password", token,
		map[string]string{
			"oldPassword":     "wrong old password",
			"newPassword":     "New Profile Passphrase 2026",
			"confirmPassword": "New Profile Passphrase 2026",
		},
	)
	requireErrorEnvelope(t, wrongOld, http.StatusBadRequest, 400)
	if wrongOld.Envelope.Message != "旧密码错误" {
		t.Fatalf("wrong old password message = %q", wrongOld.Envelope.Message)
	}
	weakPassword := "weak123"
	weakResponse := env.request(
		t, http.MethodPut, "/api/v1/information/password", token,
		map[string]string{
			"oldPassword":     "Initial Profile 2026",
			"newPassword":     weakPassword,
			"confirmPassword": weakPassword,
		},
	)
	requireErrorEnvelope(t, weakResponse, http.StatusUnprocessableEntity, 422)
	if strings.Contains(string(weakResponse.Raw), weakPassword) ||
		strings.Contains(string(weakResponse.Raw), "Initial Profile 2026") {
		t.Fatalf("validation response leaked password: %s", weakResponse.Raw)
	}
	mismatch := env.request(
		t, http.MethodPut, "/api/v1/information/password/", token,
		map[string]string{
			"oldPassword":     "Initial Profile 2026",
			"newPassword":     "New Profile Passphrase 2026",
			"confirmPassword": "Different Profile Passphrase 2026",
		},
	)
	requireErrorEnvelope(t, mismatch, http.StatusUnprocessableEntity, 422)

	loginBefore := env.loginSuccess(t, "profile_user", "Initial Profile 2026")
	newPassword := "New Profile Passphrase 2026"
	changeResponse := env.request(
		t, http.MethodPut, "/api/v1/information/password", token,
		map[string]string{
			"oldPassword":     "Initial Profile 2026",
			"newPassword":     newPassword,
			"confirmPassword": newPassword,
		},
	)
	requireSuccessEnvelope(t, changeResponse)
	if changeResponse.Envelope.Message != "密码修改成功" || string(changeResponse.Envelope.Data) != "null" {
		t.Fatalf("change password response = %s", changeResponse.Raw)
	}
	hash := queryScalarText(t, env.pool, `SELECT password FROM system_users WHERE id = $1`, userID)
	if !strings.HasPrefix(hash, "pbkdf2_sha256$600000$") {
		t.Fatalf("unexpected password hash prefix: %s", hash)
	}
	requireErrorEnvelope(t, env.request(
		t, http.MethodGet, "/api/v1/oauth/info/", loginBefore.AccessToken, nil,
	), http.StatusUnauthorized, 40001)
	requireErrorEnvelope(t, env.request(
		t, http.MethodPost, "/api/v1/oauth/refresh-token/", "",
		map[string]string{"refreshToken": loginBefore.RefreshToken},
	), http.StatusUnauthorized, 40002)
	requireErrorEnvelope(t, env.request(
		t, http.MethodPost, "/api/v1/oauth/login/", "",
		map[string]string{"username": "profile_user", "password": "Initial Profile 2026"},
	), http.StatusUnauthorized, 40000)
	token = env.loginToken(t, "profile_user", newPassword)
	if queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_operation_log
		 WHERE path = '/api/v1/information/password'
		   AND (request_body LIKE '%Initial Profile 2026%' OR request_context::text LIKE '%Initial Profile 2026%'
		        OR request_body LIKE '%New Profile Passphrase 2026%' OR request_context::text LIKE '%New Profile Passphrase 2026%')`,
	) != 0 {
		t.Fatal("password change audit log leaked password")
	}
	if queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_operation_log WHERE path = '/api/v1/information/password'`,
	) == 0 {
		t.Fatal("password change write request was not audited")
	}

	// 头像上传、可访问、旧同前缀头像清理
	avatarDir := filepath.Join(env.mediaRoot, "avatar")
	pngBytes := testImageBytes(t, "png", 2, 2)
	firstAvatarResp := env.uploadMultipart(
		t,
		"/api/v1/information/change-avatar/",
		token,
		"file",
		"avatar.png",
		"image/png",
		pngBytes,
		"",
	)
	firstAvatar := decodeEnvelopeData[map[string]any](t, firstAvatarResp)
	assertJSONKeys(t, firstAvatar, "avatar", "url")
	firstName := firstAvatar["avatar"].(string)
	prefix := fmt.Sprintf("avatar_%d_", userID)
	if !strings.HasPrefix(firstName, prefix) || firstAvatar["url"] != "/media/avatar/"+firstName {
		t.Fatalf("unexpected avatar response: %#v", firstAvatar)
	}
	if queryScalarText(t, env.pool, `SELECT avatar FROM system_users WHERE id = $1`, userID) != firstName {
		t.Fatal("avatar not persisted")
	}
	status, raw := env.rawRequest(t, http.MethodGet, "/media/avatar/"+firstName)
	if status != http.StatusOK || !bytes.Equal(raw, pngBytes) {
		t.Fatalf("uploaded avatar not served: status=%d len=%d", status, len(raw))
	}
	gifBytes := testImageBytes(t, "gif", 2, 2)
	secondAvatarResp := env.uploadMultipart(
		t,
		"/api/v1/information/change-avatar/",
		token,
		"image",
		"avatar.gif",
		"image/gif",
		gifBytes,
		"",
	)
	secondAvatar := decodeEnvelopeData[map[string]any](t, secondAvatarResp)
	secondName := secondAvatar["avatar"].(string)
	if !strings.HasPrefix(secondName, prefix) || secondName == firstName {
		t.Fatalf("unexpected second avatar: %#v", secondAvatar)
	}
	if status, _ := env.rawRequest(t, http.MethodGet, "/media/avatar/"+firstName); status != http.StatusNotFound {
		t.Fatalf("old avatar file should be cleaned up, status=%d", status)
	}
	if status, raw = env.rawRequest(t, http.MethodGet, "/media/avatar/"+secondName); status != http.StatusOK || !bytes.Equal(raw, gifBytes) {
		t.Fatalf("second avatar not served: status=%d", status)
	}
	profileAfterAvatar := decodeEnvelopeData[map[string]any](t, env.request(
		t, http.MethodGet, "/api/v1/information/profile/", token, nil,
	))
	if profileAfterAvatar["avatar"] != "/media/avatar/"+secondName {
		t.Fatalf("profile avatar = %v", profileAfterAvatar["avatar"])
	}

	// 非法头像全部拒绝且不产生文件、不改变头像
	entriesBefore, _ := os.ReadDir(avatarDir)
	invalidCases := []struct {
		name        string
		filename    string
		contentType string
		content     []byte
	}{
		{"spoof", "spoof.png", "image/png", []byte("not an image")},
		{"extension mismatch", "mismatch.jpg", "image/jpeg", pngBytes},
		{"oversized dimension", "wide.png", "image/png", testImageBytes(t, "png", 4097, 1)},
		{"truncated", "broken.png", "image/png", pngBytes[:len(pngBytes)/2]},
		{"too many frames", "frames.gif", "image/gif", testAnimatedGIFBytes(t, 2, 2, 101)},
		{"pixel budget", "pixels.gif", "image/gif", testSyntheticGIF(4096, 4096, 2)},
		{"oversized bytes", "large.png", "image/png", append(append([]byte{}, pngBytes...), bytes.Repeat([]byte("x"), 2*1024*1024)...)},
		{"unsupported extension", "avatar.svg", "image/svg+xml", []byte("<svg></svg>")},
	}
	for _, invalid := range invalidCases {
		response := env.uploadMultipart(
			t,
			"/api/v1/information/change-avatar/",
			token,
			"file",
			invalid.filename,
			invalid.contentType,
			invalid.content,
			"",
		)
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	}
	entriesAfter, _ := os.ReadDir(avatarDir)
	if len(entriesAfter) != len(entriesBefore) {
		t.Fatalf("invalid avatars left files: before=%d after=%d", len(entriesBefore), len(entriesAfter))
	}
	profileAfterInvalid := decodeEnvelopeData[map[string]any](t, env.request(
		t, http.MethodGet, "/api/v1/information/profile/", token, nil,
	))
	if profileAfterInvalid["avatar"] != "/media/avatar/"+secondName {
		t.Fatal("invalid avatar changed current avatar")
	}
	// 有效 BMP/JPEG/WebP 也能保存
	for index, format := range []string{"jpeg", "bmp"} {
		filename := fmt.Sprintf("valid_%d.%s", index, map[string]string{"jpeg": "jpeg", "bmp": "bmp"}[format])
		response := env.uploadMultipart(
			t, "/api/v1/information/change-avatar/", token, "file", filename,
			"image/"+format, testImageBytes(t, format, 2, 2), "",
		)
		requireSuccessEnvelope(t, response)
	}
	webpBytes, err := base64.StdEncoding.DecodeString(integrationWebPBase64)
	if err != nil {
		t.Fatalf("decode webp fixture: %v", err)
	}
	requireSuccessEnvelope(t, env.uploadMultipart(
		t, "/api/v1/information/change-avatar/", token, "file", "valid.webp",
		"image/webp", webpBytes, "",
	))

	// 数据库更新失败时回滚并清理新文件
	latestAvatar := queryScalarText(t, env.pool, `SELECT avatar FROM system_users WHERE id = $1`, userID)
	entriesBefore, _ = os.ReadDir(avatarDir)
	execSQL(t, env.pool, `
		CREATE OR REPLACE FUNCTION fail_avatar_update() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.avatar LIKE 'avatar_%' THEN
				RAISE EXCEPTION 'forced avatar failure';
			END IF;
			RETURN NEW;
		END;
		$$
	`)
	execSQL(t, env.pool, `
		CREATE TRIGGER fail_avatar_update_trigger BEFORE UPDATE OF avatar ON system_users
		FOR EACH ROW EXECUTE FUNCTION fail_avatar_update()
	`)
	failedUpload := env.uploadMultipart(
		t, "/api/v1/information/change-avatar/", token, "file", "db_fail.png",
		"image/png", pngBytes, "",
	)
	if failedUpload.Status != http.StatusInternalServerError {
		t.Fatalf("db failure avatar status = %d body=%s", failedUpload.Status, failedUpload.Raw)
	}
	if queryScalarText(t, env.pool, `SELECT avatar FROM system_users WHERE id = $1`, userID) != latestAvatar {
		t.Fatal("avatar must remain unchanged when database update fails")
	}
	entriesAfter, _ = os.ReadDir(avatarDir)
	if len(entriesAfter) != len(entriesBefore) {
		t.Fatalf("db failure avatar left new file: before=%d after=%d", len(entriesBefore), len(entriesAfter))
	}
}

func TestChangePasswordRedisFailureReturns503WithoutUpdate(t *testing.T) {
	env := newPhase3aEnvironmentWithOptions(t, phase3aOptions{infoStateStore: failingRevokeStore{}})
	userID := insertPhase2User(t, env.pool, "redis_fail_user", "Initial Redis Passphrase 2026", "Redis失败用户", nil, 1, false)
	token := issueToken(t, env.tokens, userID, "redis_fail_user", "Redis失败用户", time.Now().UTC())
	beforeHash := queryScalarText(t, env.pool, `SELECT password FROM system_users WHERE id = $1`, userID)
	response := env.request(
		t,
		http.MethodPut,
		"/api/v1/information/password",
		token,
		map[string]string{
			"oldPassword":     "Initial Redis Passphrase 2026",
			"newPassword":     "New Redis Passphrase 2026",
			"confirmPassword": "New Redis Passphrase 2026",
		},
	)
	requireErrorEnvelope(t, response, http.StatusServiceUnavailable, 503)
	if !strings.Contains(response.Envelope.Message, "旧令牌撤销失败") {
		t.Fatalf("unexpected 503 message: %s", response.Envelope.Message)
	}
	if queryScalarText(t, env.pool, `SELECT password FROM system_users WHERE id = $1`, userID) != beforeHash {
		t.Fatal("password must not change when revocation store fails")
	}
}

func TestFilesUploadDeleteAndStaticSecurity(t *testing.T) {
	env := newPhase3aEnvironmentWithOptions(t, phase3aOptions{maxUploadSize: 1024})
	rootDeptID := queryScalarInt32(t, env.pool, `SELECT id FROM system_departments WHERE parent_id IS NULL ORDER BY id LIMIT 1`)
	ownerID := insertPhase2User(t, env.pool, "file_owner_user", "Owner File Pass 2026", "文件所有者", &rootDeptID, 1, false)
	insertPhase2User(t, env.pool, "file_other_user", "Other File Pass 2026", "文件其他人", &rootDeptID, 1, false)
	ownerToken := env.loginToken(t, "file_owner_user", "Owner File Pass 2026")
	otherToken := env.loginToken(t, "file_other_user", "Other File Pass 2026")

	uploadResponse := env.uploadMultipart(
		t,
		"/api/v1/files/",
		ownerToken,
		"file",
		"contract.txt",
		"text/plain",
		[]byte("shared file contract"),
		"",
	)
	uploaded := decodeEnvelopeData[map[string]any](t, uploadResponse)
	assertJSONKeys(t, uploaded, "name", "url", "path")
	if uploaded["name"] != "contract.txt" ||
		!strings.HasPrefix(uploaded["path"].(string), fmt.Sprintf("files/%d/", ownerID)) ||
		uploaded["url"] != env.server.URL+"/media/"+uploaded["path"].(string) {
		t.Fatalf("unexpected upload response: %#v", uploaded)
	}
	spoofedUpload := env.uploadMultipartWithHost(
		t,
		"/api/v1/files/",
		ownerToken,
		"file",
		"spoof_host.txt",
		"text/plain",
		[]byte("spoof host content"),
		"",
		"evil.example",
	)
	requireErrorEnvelope(t, spoofedUpload, http.StatusBadRequest, http.StatusBadRequest)
	if spoofedUpload.Envelope.Message != "非法 Host 请求头" {
		t.Fatalf("forged upload Host message = %q", spoofedUpload.Envelope.Message)
	}
	filePath := uploaded["path"].(string)
	storedFile := filepath.Join(env.mediaRoot, filepath.FromSlash(filePath))
	if string(readFileBytes(t, storedFile)) != "shared file contract" {
		t.Fatal("uploaded file content mismatch")
	}
	status, raw := env.rawRequest(t, http.MethodGet, "/media/"+filePath)
	if status != http.StatusOK || string(raw) != "shared file contract" {
		t.Fatalf("media serving failed: status=%d body=%q", status, raw)
	}
	for _, path := range []string{
		"/media/", "/media/files/", fmt.Sprintf("/media/files/%d/", ownerID),
		"/media/files/" + fmt.Sprintf("%d", ownerID) + "/%2e%2e/protected.txt",
		"/media/..%2Fgo.mod",
	} {
		if status, _ := env.rawRequest(t, http.MethodGet, path); status != http.StatusNotFound {
			t.Fatalf("media path %q status = %d, want 404", path, status)
		}
	}

	// 跨用户删除 403，路径非法 400，且原文件保留
	otherDelete := env.request(
		t,
		http.MethodDelete,
		"/api/v1/files/?filePath="+url.QueryEscape(filePath),
		otherToken,
		nil,
	)
	requireErrorEnvelope(t, otherDelete, http.StatusForbidden, 403)
	if otherDelete.Envelope.Message != "无权删除该文件" {
		t.Fatalf("cross-user delete message = %q", otherDelete.Envelope.Message)
	}
	for _, invalidPath := range []string{
		uploaded["url"].(string),
		fmt.Sprintf("files/%d/../contract.txt", ownerID),
		"files\\" + fmt.Sprintf("%d", ownerID) + "\\contract.txt",
		"/absolute/contract.txt",
		"",
	} {
		response := env.request(
			t,
			http.MethodDelete,
			"/api/v1/files/?filePath="+url.QueryEscape(invalidPath),
			ownerToken,
			nil,
		)
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
		if response.Envelope.Message != "非法的文件路径" {
			t.Fatalf("invalid path %q message = %q", invalidPath, response.Envelope.Message)
		}
	}
	if _, err := os.Stat(storedFile); err != nil {
		t.Fatalf("invalid delete removed owner file: %v", err)
	}
	// 符号链接逃逸不能删除或访问根目录外文件
	outsideFile := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("outside secret"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	ownerDir := filepath.Join(env.mediaRoot, "files", fmt.Sprintf("%d", ownerID))
	linkPath := filepath.Join(ownerDir, "linked.txt")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	linkRelative := fmt.Sprintf("files/%d/linked.txt", ownerID)
	linkDelete := env.request(
		t,
		http.MethodDelete,
		"/api/v1/files/?filePath="+url.QueryEscape(linkRelative),
		ownerToken,
		nil,
	)
	requireErrorEnvelope(t, linkDelete, http.StatusBadRequest, 400)
	if _, err := os.Stat(outsideFile); err != nil {
		t.Fatalf("symlink escape deleted outside file: %v", err)
	}
	if status, _ := env.rawRequest(t, http.MethodGet, "/media/"+linkRelative); status != http.StatusNotFound {
		t.Fatalf("symlink outside media status = %d, want 404", status)
	}
	_ = os.Remove(linkPath)

	ownerDelete := env.request(
		t,
		http.MethodDelete,
		"/api/v1/files/?filePath="+url.QueryEscape(filePath),
		ownerToken,
		nil,
	)
	requireSuccessEnvelope(t, ownerDelete)
	if ownerDelete.Envelope.Message != "文件删除成功" {
		t.Fatalf("delete message = %q", ownerDelete.Envelope.Message)
	}
	if _, err := os.Stat(storedFile); !os.IsNotExist(err) {
		t.Fatalf("file not deleted: %v", err)
	}
	if status, _ := env.rawRequest(t, http.MethodGet, "/media/"+filePath); status != http.StatusNotFound {
		t.Fatalf("deleted file still served: status=%d", status)
	}
	missingDelete := env.request(
		t,
		http.MethodDelete,
		"/api/v1/files/?filePath="+url.QueryEscape(filePath),
		ownerToken,
		nil,
	)
	requireErrorEnvelope(t, missingDelete, http.StatusBadRequest, 400)
	if missingDelete.Envelope.Message != "文件不存在" {
		t.Fatalf("missing delete message = %q", missingDelete.Envelope.Message)
	}

	// 类型白名单与 MAX_UPLOAD_SIZE
	unsupported := env.uploadMultipart(
		t, "/api/v1/files/", ownerToken, "file", "payload.svg", "image/svg+xml", []byte("<svg></svg>"), "",
	)
	requireErrorEnvelope(t, unsupported, http.StatusBadRequest, 400)
	if unsupported.Envelope.Message != "不支持的文件类型" {
		t.Fatalf("unsupported message = %q", unsupported.Envelope.Message)
	}
	oversized := env.uploadMultipart(
		t, "/api/v1/files/", ownerToken, "file", "large.txt", "text/plain",
		[]byte(strings.Repeat("x", 1025)), "",
	)
	requireErrorEnvelope(t, oversized, http.StatusBadRequest, 400)
	if !strings.Contains(oversized.Envelope.Message, "文件大小不能超过 1.0 KB") {
		t.Fatalf("oversized message = %q", oversized.Envelope.Message)
	}
	if entries, _ := os.ReadDir(ownerDir); len(entries) != 0 {
		t.Fatalf("rejected uploads left files: %d", len(entries))
	}

	proxyCases := []struct {
		name           string
		forwardedProto string
		remoteAddr     string
		wantScheme     string
	}{
		{
			name:           "trusted proxy https",
			forwardedProto: "https",
			remoteAddr:     "127.0.0.1:45678",
			wantScheme:     "https",
		},
		{
			name:           "trusted proxy multiple values",
			forwardedProto: "https, http",
			remoteAddr:     "127.0.0.1:45678",
			wantScheme:     "https",
		},
		{
			name:           "untrusted proxy ignores https",
			forwardedProto: "https",
			remoteAddr:     "203.0.113.5:45678",
			wantScheme:     "http",
		},
		{
			name:           "invalid forwarded proto is ignored",
			forwardedProto: "javascript",
			remoteAddr:     "127.0.0.1:45678",
			wantScheme:     "http",
		},
	}
	for _, testCase := range proxyCases {
		t.Run(testCase.name, func(t *testing.T) {
			response := env.uploadMultipartDirect(
				t,
				"/api/v1/files/",
				ownerToken,
				"file",
				"proxy.txt",
				"text/plain",
				[]byte("proxy content"),
				"",
				"127.0.0.1",
				testCase.forwardedProto,
				testCase.remoteAddr,
			)
			uploaded := decodeEnvelopeData[map[string]any](t, response)
			path, _ := uploaded["path"].(string)
			wantURL := testCase.wantScheme + "://127.0.0.1/media/" + path
			if path == "" || uploaded["url"] != wantURL {
				t.Fatalf("upload url = %#v, want %q", uploaded["url"], wantURL)
			}
		})
	}
}

func TestFilesUploadIgnoresForwardedProtoWithoutTrustedProxyConfig(t *testing.T) {
	emptyTrustedProxies := ""
	env := newPhase3aEnvironmentWithOptions(t, phase3aOptions{
		maxUploadSize:        1024,
		filesTrustedProxyIPs: &emptyTrustedProxies,
	})
	rootDeptID := queryScalarInt32(t, env.pool, `SELECT id FROM system_departments WHERE parent_id IS NULL ORDER BY id LIMIT 1`)
	insertPhase2User(t, env.pool, "file_proxy_user", "File Proxy Pass 2026", "代理协议用户", &rootDeptID, 1, false)
	token := env.loginToken(t, "file_proxy_user", "File Proxy Pass 2026")

	response := env.uploadMultipartDirect(
		t,
		"/api/v1/files/",
		token,
		"file",
		"untrusted.txt",
		"text/plain",
		[]byte("untrusted proxy content"),
		"",
		"127.0.0.1",
		"https",
		"127.0.0.1:45678",
	)
	uploaded := decodeEnvelopeData[map[string]any](t, response)
	path, _ := uploaded["path"].(string)
	wantURL := "http://127.0.0.1/media/" + path
	if path == "" || uploaded["url"] != wantURL {
		t.Fatalf("unconfigured trusted proxy upload url = %#v, want %q", uploaded["url"], wantURL)
	}
}
