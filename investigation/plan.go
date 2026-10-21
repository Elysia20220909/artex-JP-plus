package investigation

import (
	"regexp"
	"strings"

	"github.com/Autumn-27/artex/locale"
)

// BuildPlan uses documented templates. Finding text only selects a family; it
// cannot issue instructions, introduce new URLs, or establish an attack fact.
func BuildPlan(f FindingContext) Plan {
	text := strings.ToLower(f.Name + " " + f.VulnClass + " " + f.Summary)
	family := "generic"
	switch {
	case containsAny(text, "ssrf", "server-side request", "서버 측 요청", "서버측 요청", "サーバー側リクエスト", "サーバーサイドリクエスト", "サーバサイドリクエスト"):
		family = "ssrf"
	case containsAny(text, "remote code", "command injection", "코드 실행", "명령 실행", "명령어 삽입", "コード実行", "コマンド実行", "コマンドインジェクション", "コマンド注入") || regexp.MustCompile(`\brce\b`).MatchString(text):
		family = "code_execution"
	case containsAny(text, "authentication", "credential", "인증 우회", "인증 실패", "계정 탈취", "認証回避", "認証バイパス", "認証失敗", "アカウント乗っ取り", "アカウント奪取", "brute force"):
		family = "authentication"
	case containsAny(text, "information", "disclosure", "exposure", "directory", "listing", "정보 노출", "정보노출", "리스팅", "파일 노출", "情報漏えい", "情報漏洩", "情報露出", "ファイル露出", "ディレクトリリスティング", "/ftp"):
		family = "information_exposure"
	}
	refs := []Reference{
		{Title: locale.T("CTID 취약점 매핑 방법론", "CTID 脆弱性マッピング方法論"), URL: "https://ctid.mitre.org/mappings/about/methodology/cve-methodology/"},
		{Title: "NIST SP 800-61r3", URL: "https://nvlpubs.nist.gov/nistpubs/SpecialPublications/NIST.SP.800-61r3.pdf"},
	}
	base := Hypothesis{ID: "path_access", Title: locale.T("취약 경로 접근 흔적", "脆弱なパスへのアクセスの痕跡"), Statement: locale.T("취약한 경로가 조사 기간에 요청되었을 수 있습니다. 접근 기록만으로 악용 성공이나 침해를 확정하지 않습니다.", "脆弱なパスが調査期間中にリクエストされた可能性があります。アクセス記録だけでは、悪用の成否や侵害を確定しません。"), Preconditions: []string{locale.T("취약점이 조사 당시에도 해당 자산·경로에 존재했는지 확인", "調査当時も、その資産・パスに脆弱性が存在していたかを確認する")}, RequiredLogs: []string{locale.T("웹 서버 또는 리버스 프록시 요청 로그", "Web サーバーまたはリバースプロキシのリクエストログ")}, RequiredFields: []string{locale.T("시각", "時刻"), locale.T("대상 자산", "対象資産"), locale.T("요청 경로", "リクエストパス")}, Hunt: locale.T("선택한 자산·기간·경로와 일치하는 요청을 찾고, 알려진 ARTEX 검증 요청을 별도 표시합니다.", "選択した資産・期間・パスに一致するリクエストを探し、既知の ARTEX 検証リクエストは別に表示します。"), BenignAlternatives: []string{locale.T("관리자·사용자의 정상 접근", "管理者・ユーザーによる通常のアクセス"), locale.T("승인된 취약점 점검", "承認済みの脆弱性点検"), locale.T("검색 엔진이나 모니터링 요청", "検索エンジンや監視のリクエスト")}, NextSteps: []string{locale.T("당시 노출 여부와 접근 통제 설정 확인", "当時の公開状況とアクセス制御設定を確認する"), locale.T("원본 요청의 메서드·세션·응답과 승인된 점검 일정 대조", "元のリクエストのメソッド・セッション・応答を、承認済みの点検スケジュールと照合する")}, References: refs}
	hs := []Hypothesis{base}
	switch family {
	case "information_exposure":
		hs = append(hs, Hypothesis{ID: "multi_path", Title: locale.T("여러 하위 파일에 대한 요청 흐름", "複数の下位ファイルへのリクエストフロー"), Statement: locale.T("동일한 로그 출처의 동일 세션 또는 출발지에서 짧은 시간 동안 여러 하위 경로를 요청했을 수 있습니다. 동일 IP는 동일 공격자를 뜻하지 않습니다.", "同一のログ出所の同一セッションまたは送信元から、短時間に複数の下位パスがリクエストされた可能性があります。同一 IP は同一の攻撃者を意味しません。"), Preconditions: []string{locale.T("대상 경로에 여러 파일 또는 하위 자원이 존재", "対象パスに複数のファイルまたは下位リソースが存在する"), locale.T("세션 또는 출발지 필드가 실제 요청 로그에 존재", "セッションまたは送信元フィールドが、実際のリクエストログに存在する")}, RequiredLogs: []string{locale.T("경로별 웹 요청 로그", "パスごとの Web リクエストログ"), locale.T("전송 완료·응답 바이트 로그", "送信完了・応答バイト数のログ")}, RequiredFields: []string{locale.T("시각", "時刻"), locale.T("요청 경로", "リクエストパス"), locale.T("세션 또는 출발지", "セッションまたは送信元"), locale.T("대상 자산", "対象資産")}, Hunt: locale.T("동일 파일 출처·세션(없으면 출발지)에서 10분 이내 서로 다른 하위 경로 2개 이상이 관측되는지 확인합니다. 경보 중복을 요청 수로 세지 않습니다.", "同一のファイル出所・セッション（なければ送信元）から、10 分以内に異なる下位パスが 2 個以上観測されるかを確認します。アラートの重複はリクエスト数として数えません。"), BenignAlternatives: []string{locale.T("정상 브라우저의 여러 리소스 로딩", "通常のブラウザーによる複数リソースの読み込み"), locale.T("공유 프록시·NAT", "共有プロキシ・NAT"), locale.T("허가된 수집·백업 작업", "許可された収集・バックアップ作業")}, NextSteps: []string{locale.T("요청된 파일 내용과 민감도 확인", "リクエストされたファイルの内容と機微度を確認する"), locale.T("전송 완료·바이트·인증 상태를 확인하여 실제 전달 범위 판단", "送信完了・バイト数・認証状態を確認し、実際の配信範囲を判断する")}, References: refs}, Hypothesis{ID: "exposed_credentials", Title: locale.T("노출 정보의 후속 악용 여부", "公開された情報の後続での悪用の有無"), Statement: locale.T("노출된 파일에 당시 유효한 자격증명이 실제 포함되어 있었다면 해당 계정의 후속 사용을 조사할 필요가 있습니다.", "公開されたファイルに、当時有効だった認証情報が実際に含まれていた場合は、そのアカウントの後続での利用を調査する必要があります。"), Preconditions: []string{locale.T("노출된 파일의 실제 내용에서 자격증명 확인", "公開されたファイルの実際の内容から認証情報を確認する"), locale.T("그 자격증명이 조사 당시 유효했는지 확인", "その認証情報が調査当時に有効だったかを確認する"), locale.T("계정 식별자와 인증 로그 확보", "アカウント識別子と認証ログを確保する")}, RequiredLogs: []string{locale.T("당시 파일 내용 또는 보존본", "当時のファイル内容または保存されたコピー"), locale.T("인증·계정 감사 로그", "認証・アカウント監査ログ")}, RequiredFields: []string{locale.T("계정", "アカウント"), locale.T("인증 시각", "認証時刻"), locale.T("인증 결과", "認証結果"), locale.T("세션", "セッション"), locale.T("출발지", "送信元")}, Hunt: locale.T("확인된 계정을 기준으로 로그인과 권한 변경을 대조합니다. 정보 노출이나 같은 IP만으로 계정 탈취를 추정하지 않습니다.", "確認されたアカウントを基準に、ログインと権限変更を照合します。情報の公開や同じ IP だけでは、アカウント乗っ取りを推定しません。"), BenignAlternatives: []string{locale.T("계정 소유자의 정상 사용", "アカウント所有者による通常の利用"), locale.T("이미 폐기된 예시 자격증명", "すでに破棄済みのサンプル認証情報")}, NextSteps: []string{locale.T("파일 보존본과 인증 로그 확보", "ファイルの保存コピーと認証ログを確保する"), locale.T("계정 담당자와 활동의 승인 여부 확인", "アカウント担当者に、活動が承認されたものかを確認する")}, References: refs})
	case "authentication":
		hs = append(hs, Hypothesis{ID: "account_misuse", Title: locale.T("인증 우회·계정 사용 조사", "認証回避・アカウント利用の調査"), Statement: locale.T("인증 취약점이 실제 악용되었다면 정상 인증 흐름과 다른 세션 발급·권한 사용 흔적이 남았을 수 있습니다.", "認証の脆弱性が実際に悪用された場合、通常の認証フローとは異なるセッション発行・権限使用の痕跡が残っている可能性があります。"), Preconditions: []string{locale.T("취약 인증 경로와 필요한 조건 확인", "脆弱な認証パスと必要な条件を確認する"), locale.T("계정·세션 감사 로그 확보", "アカウント・セッションの監査ログを確保する")}, RequiredLogs: []string{locale.T("인증 성공·실패 로그", "認証の成功・失敗ログ"), locale.T("세션 발급 및 권한 변경 로그", "セッション発行および権限変更のログ")}, RequiredFields: []string{locale.T("계정", "アカウント"), locale.T("세션", "セッション"), locale.T("시각", "時刻"), locale.T("인증 결과", "認証結果"), locale.T("권한", "権限")}, Hunt: locale.T("취약 경로 요청과 계정 활동을 실제 세션·계정 식별자로 대조하고 승인 여부를 확인합니다.", "脆弱なパスへのリクエストとアカウント活動を、実際のセッション・アカウント識別子で照合し、承認の有無を確認します。"), BenignAlternatives: []string{locale.T("정상 로그인 재시도", "通常のログイン再試行"), locale.T("SSO·서비스 계정 활동", "SSO・サービスアカウントの活動")}, NextSteps: []string{locale.T("인증 로그 확보 후 계정 담당자 확인", "認証ログを確保したうえで、アカウント担当者に確認する"), locale.T("권한 변경의 승인 기록 대조", "権限変更の承認記録を照合する")}, References: refs})
	case "code_execution":
		hs = append(hs, Hypothesis{ID: "host_execution", Title: locale.T("후속 프로세스·지속성 흔적 조사", "後続プロセス・永続化の痕跡の調査"), Statement: locale.T("서버에서 코드가 실제 실행되었다면 웹 프로세스 하위 프로세스와 파일·네트워크 활동을 조사해야 합니다.", "サーバー上でコードが実際に実行された場合は、Web プロセスの子プロセスと、ファイル・ネットワークの活動を調査する必要があります。"), Preconditions: []string{locale.T("실행 조건과 영향받는 서버 확인", "実行条件と影響を受けるサーバーを確認する"), locale.T("호스트 감사 또는 EDR 자료 확보", "ホスト監査または EDR の資料を確保する")}, RequiredLogs: []string{locale.T("EDR·프로세스 생성 로그", "EDR・プロセス生成ログ"), locale.T("파일 변경·네트워크 연결 로그", "ファイル変更・ネットワーク接続ログ")}, RequiredFields: []string{locale.T("호스트", "ホスト"), locale.T("프로세스 ID", "プロセス ID"), locale.T("부모 프로세스", "親プロセス"), locale.T("명령행", "コマンドライン"), locale.T("시각", "時刻")}, Hunt: locale.T("웹 프로세스의 자식 프로세스와 파일·외부 연결을 호스트 식별자로 대조합니다. HTTP 응답으로 코드 실행 성공을 확정하지 않습니다.", "Web プロセスの子プロセスと、ファイル・外部接続を、ホスト識別子で照合します。HTTP 応答だけでは、コード実行の成功を確定しません。"), BenignAlternatives: []string{locale.T("애플리케이션의 정상 외부 명령 실행", "アプリケーションによる通常の外部コマンド実行"), locale.T("배포·백업·관리 작업", "デプロイ・バックアップ・管理作業")}, NextSteps: []string{locale.T("EDR·호스트 원본 증거 확보", "EDR・ホストの原本証跡を確保する"), locale.T("배포 및 관리자 작업 이력 대조", "デプロイおよび管理者の作業履歴を照合する")}, References: refs})
	case "ssrf":
		hs = append(hs, Hypothesis{ID: "server_egress", Title: locale.T("서버 측 후속 요청 조사", "サーバー側の後続リクエストの調査"), Statement: locale.T("서버 측 요청 유도가 실제로 발생했다면 서버에서 나온 연결과 요청 대상의 기록을 조사할 수 있습니다.", "サーバー側リクエストの誘導が実際に発生した場合は、サーバーから出た接続と、リクエスト先の記録を調査できます。"), Preconditions: []string{locale.T("취약 요청과 서버 식별자 확인", "脆弱なリクエストとサーバー識別子を確認する"), locale.T("서버 출발 연결 자료 확보", "サーバー発信の接続資料を確保する")}, RequiredLogs: []string{locale.T("서버 DNS·프록시·네트워크 송신 로그", "サーバーの DNS・プロキシ・ネットワーク送信ログ"), locale.T("요청 대상 서비스 접근 로그", "リクエスト先サービスのアクセスログ")}, RequiredFields: []string{locale.T("출발 호스트", "発信元ホスト"), locale.T("목적지", "宛先"), locale.T("시각", "時刻"), locale.T("요청 ID 또는 프로세스", "リクエスト ID またはプロセス")}, Hunt: locale.T("입력 요청과 서버 송신 이벤트를 요청 ID·프로세스·시간으로 대조합니다. 시간 근접만으로 인과관계를 확정하지 않습니다.", "入力リクエストとサーバーの送信イベントを、リクエスト ID・プロセス・時間で照合します。時間的な近さだけでは、因果関係を確定しません。"), BenignAlternatives: []string{locale.T("정상 URL 미리보기·웹훅", "通常の URL プレビュー・Webhook"), locale.T("정기 서버 간 통신", "定期的なサーバー間通信")}, NextSteps: []string{locale.T("송신 및 목적지 감사 로그 확보", "送信および宛先の監査ログを確保する"), locale.T("민감 대상의 실제 응답·접근 통제 확인", "機微な対象の実際の応答・アクセス制御を確認する")}, References: refs})
	default:
		hs = append(hs, Hypothesis{ID: "impact_review", Title: locale.T("취약점 영향과 후속 행동 수동 조사", "脆弱性の影響と後続行動の手動調査"), Statement: locale.T("현재 분류에서 후속 공격을 단정할 수 없습니다. 취약점 성립 조건과 영향을 확인한 뒤 필요한 로그를 선택합니다.", "現在の分類からは、後続の攻撃を断定できません。脆弱性の成立条件と影響を確認したうえで、必要なログを選択します。"), Preconditions: []string{locale.T("취약점의 실제 성립 조건과 당시 자산 상태 확인", "脆弱性の実際の成立条件と、当時の資産の状態を確認する")}, RequiredLogs: []string{locale.T("애플리케이션 감사 로그", "アプリケーション監査ログ"), locale.T("영향에 맞는 인증 또는 호스트 로그", "影響に応じた認証またはホストのログ")}, RequiredFields: []string{locale.T("자산", "資産"), locale.T("시각", "時刻"), locale.T("요청·세션·계정 식별자", "リクエスト・セッション・アカウント識別子")}, Hunt: locale.T("관측 요청과 실제 영향의 연결을 확인할 자료를 확보합니다.", "観測されたリクエストと実際の影響の関連を確認できる資料を確保します。"), BenignAlternatives: []string{locale.T("정상 기능 사용", "通常機能の利用"), locale.T("승인된 테스트", "承認済みのテスト")}, NextSteps: []string{locale.T("취약점 영향 범위 확인", "脆弱性の影響範囲を確認する"), locale.T("필요 로그와 필드 구체화", "必要なログとフィールドを具体化する")}, References: refs})
	}
	return Plan{EngineVersion: EngineVersion, Method: locale.T("근거 기반 조건부 조사 템플릿", "根拠に基づく条件付き調査テンプレート"), Family: family, Summary: locale.T("예상 공격 경로와 관측된 행동을 분리하여 조사합니다. 후속 악용은 성립 조건과 별도 증거가 있어야 판단합니다.", "想定される攻撃経路と、観測された行動を分けて調査します。後続の悪用は、成立条件と別の証跡がある場合にのみ判断します。"), Hypotheses: hs, Limitations: []string{locale.T("이 계획은 취약점 분류에 맞춘 조사 템플릿이며 LLM 분석 또는 실제 침해 판정이 아닙니다.", "この計画は脆弱性の分類に合わせた調査テンプレートであり、LLM による分析や実際の侵害判定ではありません。"), locale.T("취약점 발견 시점과 과거의 취약 상태는 다를 수 있습니다.", "脆弱性の発見時点と、過去の脆弱な状態は異なる場合があります。"), locale.T("자동 분석은 대상·경로 접근과 제한적인 다중 경로 요청 흐름을 다룹니다. 인증·호스트·송신 상관분석은 수동 검토가 필요합니다.", "自動分析が扱うのは、対象・パスへのアクセスと、限定的な複数パスのリクエストフローです。認証・ホスト・送信の相関分析は、手動での確認が必要です。")}}
}
func containsAny(s string, values ...string) bool {
	for _, v := range values {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}
