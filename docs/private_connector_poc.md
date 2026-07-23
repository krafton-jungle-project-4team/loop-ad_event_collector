# Customer-side Private Connector PoC

이 PoC는 고객사 DB별 전용 코드를 LoopAd 클라우드에 넣는 대신, 고객사 네트워크
안에서 실행되는 Connector가 공통 `SourceEvent`로 읽은 데이터를 가명처리하는
경계를 검증합니다. 현재 구현된 입력 adapter는 JSONL이며 PostgreSQL, MySQL,
warehouse adapter가 추가될 때도 `SourceEvent` 이후의 가명처리와 전송 코드는
공유합니다.

## 실행

HMAC 키와 전송 token은 파일이나 명령행 인자로 전달하지 않습니다.

```bash
export CUSTOMER_HMAC_KEY='32바이트 이상의 고객사 소유 비밀키'
go run ./cmd/private-connector-poc \
  --input-path ./examples/private-connector-input.jsonl \
  --output-path /tmp/loopad-private-events.jsonl \
  --project-id demo_project \
  --identity-namespace hotel-customer \
  --identity-key-version key-v1 \
  --policy-version privacy-policy.v1 \
  --purpose-ids personalized_marketing \
  --hmac-key-env CUSTOMER_HMAC_KEY
```

`--endpoint`를 생략하면 가명처리된 JSONL만 생성합니다. 전송을 검증할 때만
`--connector-token-env`와 함께 지정합니다.

Collector 런타임은 `LOOPAD_PRIVATE_CONNECTOR_CREDENTIALS_FILE`이 없더라도
정상 기동합니다. 실험 경로를 열 때만 다음 형식의 권한 `0600` 파일을 명시합니다.

```json
{
  "project_tokens": {
    "demo_project": "외부 비밀 저장소에서 주입한 token"
  }
}
```

이 PoC는 특정 고객사 DB connector, 비밀 회전, 삭제 요청 orchestration,
법적 동의 문구를 완성한 제품이 아닙니다. 발표에서는 고객사 내부 가명처리 경계를
코드로 검증했다고 설명하며 법적 준수나 운영 준비 완료로 표현하지 않습니다.
