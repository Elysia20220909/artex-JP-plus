// 지원 locale 과 기본값. 이 저장소는 ARTEX 한국어판이므로 기본 locale 은 "ko" 이고,
// 원문 대조(상류 업데이트 비교)를 위해 중국어 "zh" 를, 일본어판 빌드를 위해 "ja" 를 함께 둔다.
export const LOCALES = ["ko", "zh", "ja"] as const;
export type Locale = (typeof LOCALES)[number];
export const DEFAULT_LOCALE: Locale = "ko";

// 활성 locale 을 빌드 시점에 결정한다. 정적 내보내기(next.config 의 output: "export")와
// 호환되어야 하므로 cookies()·headers() 같은 동적 API 를 쓰지 않고 환경변수만 읽는다.
// NEXT_PUBLIC_LOCALE 이 비었거나 지원 목록 밖이면 기본값(ko)으로 떨어진다.
export function resolveLocale(): Locale {
  const raw = process.env.NEXT_PUBLIC_LOCALE;
  return LOCALES.includes(raw as Locale) ? (raw as Locale) : DEFAULT_LOCALE;
}

// 날짜·시각 서식에 쓰는 BCP 47 태그. 한국어판 화면이 "ko-KR" 로 고정해 두던 값을
// 활성 locale 에 맞춰 바꾼다. 빌드 시점에 정해지므로 정적 내보내기와 호환된다.
const DATE_LOCALE_BY_LOCALE: Record<Locale, string> = {
  ko: "ko-KR",
  zh: "zh-CN",
  ja: "ja-JP",
};

export const DATE_LOCALE = DATE_LOCALE_BY_LOCALE[resolveLocale()];

// React 밖(lib/·API 계층)에서 쓰는 문구 분기. next-intl 의 훅을 쓸 수 없는 곳에서만 쓰고,
// 화면 문구는 messages/*.json 에 둔다. zh 는 원문 보존 대상이라 ko 문구로 떨어진다.
export function byLocale(ko: string, ja: string): string {
  return resolveLocale() === "ja" ? ja : ko;
}
