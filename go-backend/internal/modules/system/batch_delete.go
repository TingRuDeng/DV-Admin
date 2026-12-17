package system

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
)

// normalizeBatchIDs 校验、去重并保留首次出现顺序的批量 ID。
func normalizeBatchIDs(raw json.RawMessage, resourceName string, requireNonEmpty bool) ([]int32, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		if requireNonEmpty {
			return nil, validationError(resourceName + " ID 列表不能为空")
		}
		return []int32{}, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		if requireNonEmpty {
			return nil, validationError(resourceName + " ID 列表不能为空")
		}
		return nil, validationError(resourceName + " ID 必须为正整数")
	}
	if len(items) == 0 {
		if requireNonEmpty {
			return nil, validationError(resourceName + " ID 列表不能为空")
		}
		return []int32{}, nil
	}
	normalized := make([]int32, 0, len(items))
	seen := make(map[int32]struct{}, len(items))
	for _, item := range items {
		text := string(bytes.TrimSpace(item))
		if text == "" || text == "true" || text == "false" || text == "null" || text[0] == '"' {
			return nil, validationError(resourceName + " ID 必须为正整数")
		}
		value, err := strconv.ParseInt(text, 10, 64)
		if err != nil || value < 1 || value > math.MaxInt32 {
			return nil, validationError(resourceName + " ID 必须为正整数")
		}
		id := int32(value)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		normalized = append(normalized, id)
	}
	return normalized, nil
}

func buildBatchDeleteResult(
	ids []int32,
	successItems []BatchDeleteSuccessItem,
	failures []BatchDeleteFailure,
) BatchDeleteResult {
	if successItems == nil {
		successItems = make([]BatchDeleteSuccessItem, 0)
	}
	if failures == nil {
		failures = make([]BatchDeleteFailure, 0)
	}
	successCount := len(successItems)
	failedCount := len(failures)
	status := "succeeded"
	if failedCount > 0 && successCount == 0 {
		status = "failed"
	} else if failedCount > 0 {
		status = "partial_failed"
	}
	return BatchDeleteResult{
		Status:         status,
		TotalCount:     len(ids),
		SuccessCount:   successCount,
		FailedCount:    failedCount,
		ProcessedCount: successCount + failedCount,
		SuccessItems:   successItems,
		Failures:       failures,
	}
}
