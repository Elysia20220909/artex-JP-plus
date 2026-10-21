// Package locale은 백엔드가 사용자에게 보내는 응답 문구의 언어를 고른다.
//
// 결정은 프로세스 시작 시 한 번, 환경 변수 ARTEX_LOCALE 을 읽어 끝난다(웹 UI 가
// NEXT_PUBLIC_LOCALE 을 빌드 시점에 고르는 것과 같은 방식). 그래서 패키지 전역
// 변수(var errXxx = locale.T(...))에서 호출해도 안전하며, 실행 중 전환은 지원하지
// 않는다. 기본값은 "ko"(한국어)이고, "ja"(일본어)를 추가로 지원한다. 그 밖의 값은
// 알 수 없는 설정으로 보아 기본값으로 떨어진다.
//
// 번역 대상은 사용자에게 노출되는 응답(오류 메시지·알림·리포트 본문)뿐이다. 에이전트
// 성능을 좌우하는 내부 추론 프롬프트(agent/prompt.go 의 행동 지침 본문)는 이 패키지를
// 쓰지 않고 원문을 그대로 유지한다.
package locale

import "os"

// Lang은 지원하는 로케일 값이다.
type Lang string

const (
	KO Lang = "ko"
	JA Lang = "ja"
)

// current는 ARTEX_LOCALE 환경 변수를 읽어 로케일을 고정한다. 패키지 var 초기화
// 시점(프로세스 시작)에 딱 한 번 평가되도록 sync.Once 대신 단순 var 로 둔다.
var current = resolve(os.Getenv("ARTEX_LOCALE"))

func resolve(v string) Lang {
	if Lang(v) == JA {
		return JA
	}
	return KO
}

// Current는 지금 프로세스가 쓰는 로케일을 돌려준다.
func Current() Lang {
	return current
}

// T는 로케일에 맞는 문구를 고른다. ko 는 항상 필수이며, 일본어 번역이 아직 없는
// 자리에서는 ja 인자에 ko 와 같은 문자열을 그대로 넣어 둔다(TODO 로 남기지 않고
// 일단 한국어가 그대로 보이게 해서, 조용히 깨지는 것보다 눈에 띄게 한다).
func T(ko, ja string) string {
	if current == JA {
		return ja
	}
	return ko
}

// SetForTest는 테스트에서만 로케일을 임시로 바꾼다. 반환되는 함수를 defer 로
// 호출해 원래 값으로 되돌린다. 프로덕션 코드에서는 쓰지 않는다(로케일은 시작 시
// 한 번만 정해진다는 설계를 테스트 밖에서 깨지 않기 위함).
func SetForTest(l Lang) func() {
	prev := current
	current = l
	return func() { current = prev }
}
