package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/securitysource"
)

// The wire allowance accounts for JSON escaping. ParseUpload independently
// bounds the actual UTF-8 file bytes and rows; no path or URL is ever opened.
const maxPurpleUploadRequestBytes = 24 << 20

func (s *Server) uploadDefenseExecution(w http.ResponseWriter, r *http.Request) {
	findingID, ok := purpleFindingID(w, r)
	if !ok {
		return
	}
	executionID, ok := defenseExecutionID(w, r)
	if !ok {
		return
	}
	pg := s.pg(w)
	if pg == nil {
		return
	}
	execution, err := pg.GetDefenseExecutionForCollection(r.Context(), findingID, executionID)
	if err != nil {
		writePurpleError(w, err)
		return
	}
	if execution.SourceKind != "file" {
		writeErr(w, http.StatusConflict, locale.T("Splunk 연결 실행에는 파일을 업로드할 수 없습니다. 파일 연결로 새 실행을 시작해 주세요", "Splunk 接続の実行にはファイルをアップロードできません。ファイル接続で新しい実行を開始してください"))
		return
	}
	query, windowComplete, err := defenseExecutionWindow(execution, time.Now().UTC())
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	var snapshot struct {
		Config securitysource.FileConfig `json:"config"`
	}
	if json.Unmarshal(execution.SourceSnapshot, &snapshot) != nil {
		writeErr(w, http.StatusConflict, locale.T("실행 당시 파일 연결 설정을 읽지 못했습니다", "実行時点のファイル接続設定を読み取れませんでした"))
		return
	}
	select {
	case defenseCollectSlots <- struct{}{}:
		defer func() { <-defenseCollectSlots }()
	default:
		writeErr(w, http.StatusTooManyRequests, locale.T("다른 증거 수집이 진행 중입니다. 잠시 후 다시 시도해 주세요", "別の証跡収集が進行中です。しばらくしてから、もう一度お試しください"))
		return
	}
	var input securitysource.FileUpload
	if !decodePurpleRequestLimit(w, r, &input, maxPurpleUploadRequestBytes) {
		return
	}
	evidence, err := securitysource.ParseUpload(snapshot.Config, input, query)
	if err != nil {
		if errors.Is(err, securitysource.ErrInvalid) {
			writeErr(w, http.StatusBadRequest, err.Error())
		} else {
			writeErr(w, http.StatusBadRequest, locale.T("로그 파일을 분석하지 못했습니다. 지원 형식과 필드 설정을 확인해 주세요", "ログファイルを分析できませんでした。対応形式とフィールド設定を確認してください"))
		}
		return
	}
	if !windowComplete {
		evidence.Complete = false
		evidence.Warnings = append(evidence.Warnings, locale.T("진단 종료 후 60초의 관측 기간이 아직 끝나지 않았습니다. 이후 전체 기간의 로그를 다시 업로드해 주세요", "診断の終了後、60秒の観測期間がまだ終わっていません。終了後に、全期間のログをもう一度アップロードしてください"))
	}
	assessment, err := pg.SaveDefenseAssessment(r.Context(), findingID, executionID, evidence)
	if err != nil {
		writePurpleError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, assessment)
}
