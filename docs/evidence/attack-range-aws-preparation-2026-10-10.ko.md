> 이 저장소의 기본 문서는 일본어입니다. 한국어 UI 는 `ARTEX_LOCALE=ko`（프론트엔드는 `NEXT_PUBLIC_LOCALE=ko`）로 고릅니다.

# Attack Range AWS 구축 전 설정 검증

2026-10-10 23:32 KST에 [AWS 실습 준비안](../attack-range-aws-plan.md)의 비공개 Terraform 설정을 실제 로컬 Docker에서 검증했습니다. AWS 계정 인증·실제 계획 조회·서버 생성 결과가 아닙니다.

| 항목 | 확인 결과 |
| --- | --- |
| 공식 소스 | `fc9b9e719d8835da0bbb5c20d46c52a9778d64e2`; 상류 체크아웃 변경 없음 |
| 실행 이미지 | 기존 공식 소스로 빌드한 `aegis-attack-range-api:fc9b9e719d88` |
| Terraform | `1.14.4` 고정 |
| AWS 공급자 | `6.68.0` 고정, lock 파일 확인 |
| VPC 모듈 | `6.7.3` 고정, 설치 메타데이터 확인 |
| 실제 `init -backend=false` | 종료 코드 0 |
| 실제 `validate` | 종료 코드 0 |
| 준비 이후 무결성 | 소스·변수 해시와 공급자·모듈 버전 확인 통과 |
| 단위 검증 | 관리 도구 15개, 계획 검토 22개, 종료 장치 17개: 총 54개 통과 |
| AWS 인증 사용·plan·apply | 수행하지 않음 |
| 원격 IAM·Lambda·예약 설치 | 수행하지 않음 |

공급자 lock 파일 SHA-256: `9f622bef5bc604bdf62031c114aa905713d8d479e3f9d52e48bb3bb076a3a65a`.

처음 실제 init에서 공급자 선언의 HCL 문법 오류를 발견해 수정한 뒤 새 개인 설정으로 재검증했습니다. 기존 개인 폴더를 덮어쓰지 않았으며 모든 설정·암호·로그·계획 자료는 Git에서 제외되는 `.local-runtime/`에만 보관했습니다. 현재 공인 IP는 공식 AWS 확인 서비스로 조회해 `/32` 제한에 사용했고 공개 증적에 포함하지 않았습니다. 해당 컨테이너에는 AWS 인증 폴더를 연결하지 않았습니다.

단위 검증은 다른 계정·세션·만료 태그, 공개 수신, 추가 자원, 디스크 조건, EC2 종료 보호, 미확정 계획, 비동기 삭제·부분 실패·삭제 상한을 확인합니다. Lambda 입력·IAM/예약 자료는 정적으로 검토했지만, **단위 검사와 Terraform 설정 검증만으로 실제 자원 삭제·IAM 권한·비용 상한을 보장하지 않습니다.** 실제 계정 인증 후 읽기 전용 plan, 원격 종료 장치 점검, 동일 saved plan 적용과 호스트 구성·로그 수집을 진행해야 합니다.

관련 코드: [계획 준비·검토](../../lab/attack-range/aws_plan.py), [종료 자료 생성](../../lab/attack-range/aws_ttl.py), [종료 Lambda](../../lab/attack-range/aws_cleanup.py).
