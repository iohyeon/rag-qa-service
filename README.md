# rag-qa-service

마크다운 코퍼스에 대해 자연어로 묻고, **근거를 인용한 답**을 받는 RAG QA 서비스. Go 본체 + 로컬 임베딩 사이드카 + pgvector + Claude.

naive RAG 골격(임베딩 → 검색 → 생성)에 **계층 방어 할루시네이션 가드**를 얹은 것이 차별점이다.

- **1층 · 규칙**: 답의 `[n]` 인용이 컨텍스트 범위 안인지, 인용이 하나라도 있는지 검사한다. 지어낸 인용 번호와 근거 미표기를 싸게 걸러낸다. 단, 인용된 청크가 실제로 그 문장을 뒷받침하는지는 보지 못한다(`[1]`을 아무 문장에나 붙여도 통과).
- **2층 · LLM-as-judge**: 1층을 통과한 답에 한해, 답변과 근거(검색된 청크)를 별도 LLM 호출에 주고 "각 주장이 근거로 실제 뒷받침되는가"를 구조화 출력(JSON: `grounded`, `unsupported`)으로 판정한다. 1층이 못 잡는 의미적 비약을 잡는다.

싼 층(규칙)을 먼저 돌려 명백한 실패를 걸러내고, 비싼 층(judge)은 규칙만으로 판정할 수 없는 답에만 호출한다.

## 아키텍처

```
질문 ─┐
      ▼
  [Go 본체] ──HTTP──▶ [임베딩 사이드카]   Python sentence-transformers (384d, 다국어)
      │                 색인·질의 동일 모델, API 키 불필요
      ├──────────────▶ [pgvector]         HNSW / 코사인, 벡터+출처 메타데이터 한 테이블
      └──────────────▶ [Claude API]       생성(인용 강제) → [가드 1층·규칙] → [가드 2층·judge]
```

- **색인(offline)**: `## ` 헤더 기준 청킹 + overlap → 배치 임베딩 → `chunks` upsert(content_hash 로 재색인 멱등).
- **질의(online)**: 질문 임베딩 → 코사인 top-k 검색 → 번호 컨텍스트로 프롬프트 조립 → Claude 스트리밍 생성 → 1층 `[n]` 인용 검증 → (통과분에 한해) 2층 LLM-as-judge 근거 대조.

임베딩을 Go 에서 직접 돌리는 대신 사이드카로 분리한 이유: sentence-transformers 는 Python 생태계라, 얇은 임베딩 서비스로 떼어 두면 색인·질의가 같은 모델을 쓰도록 강제하기 쉽고 본체는 순수 Go 로 남는다.

## 사전 준비

- Docker / Docker Compose
- Go 1.25+ (의존성 `jackc/pgx/v5`, `anthropics/anthropic-sdk-go` 가 요구하는 최소 버전)
- Anthropic API 키(생성 단계에만 필요, 임베딩·검색은 키 없이 동작)

## 실행

```bash
cp .env.example .env
# .env 에 ANTHROPIC_API_KEY 채우기

# 1) pgvector + 임베딩 사이드카 기동 (첫 실행은 모델 다운로드로 수 분)
make up
make health          # {"status":"ok","dim":384} 나오면 준비 완료

# 2) 코퍼스 색인
make index

# 3) 질문
make ask Q="분산락 TTL이 트랜잭션보다 먼저 만료되면 무슨 일이 생기나?"
```

출력 예시:

```
Q: 분산락 TTL이 트랜잭션보다 먼저 만료되면 무슨 일이 생기나?

A: 작업이 길어져 TTL이 트랜잭션보다 먼저 만료되면 락이 풀린 것으로 간주되어
   다른 프로세스가 같은 락을 획득한다 [1]. 그 결과 두 프로세스가 같은 자원을
   동시에 수정해 경쟁 조건이 발생한다 [1].

[출처]
  [1] redis-distributed-lock.md / TTL 이 트랜잭션보다 먼저 만료되면 (거리 0.142)
  ...

[가드 1층·규칙] PASS - 인용 검증 통과
[가드 2층·judge] PASS - 모든 주장이 근거로 뒷받침됨

[관측] 검색 38ms, 생성 1120ms
```

2층은 `JUDGE_ENABLED` 로 켜고 끈다(기본 켜짐). 끄면 `[가드 2층·judge] OFF` 로 표시되고 1층만 돈다.

## 코퍼스 교체

`corpus/` 에 마크다운을 넣고 `make index` 를 다시 돌리면 된다. 저장소에는 동작 확인용 샘플만 들어 있다. 본인 블로그·노트를 색인하려면 그 폴더를 `--dir` 로 지정한다.

```bash
go run ./cmd/index --dir /path/to/your/markdown
```

## 설계 문서

이 구현의 아키텍처 결정·트레이드오프는 학습 노트 `기술 공부/AI/RAG/00. [설계] pgvector RAG QA 서비스 최소 아키텍처` 에 정리했다. 개념 근거(청킹·임베딩·HNSW·인용 가드)는 같은 폴더 01~14 노트에 있다.

## 범위와 다음 단계

포함: 색인, 코사인 검색, 인용 강제 생성, 계층 방어 가드(1층 규칙 + 2층 LLM-as-judge), 지연 로깅.

**2층 judge 의 정직한 한계**(코드가 실제로 하는 그대로):
- 자기편향: 판정 모델이 생성 모델과 같은 Claude 계열이라 두 모델의 오류가 상관될 수 있다.
- 주장 분해를 규칙적으로 하지 않는다. 답변을 문장 단위로 쪼개 인용과 1:1로 대조하는 게 아니라, 답변 전체를 통째로 판정 모델에 준다. `unsupported` 는 판정 모델이 스스로 지목한 문장이다.
- 근거를 전부 한꺼번에 준다. "인용 `[n]` 이 문장 n 을 뒷받침하는가"가 아니라 "검색된 근거 전체로 답변이 뒷받침되는가"를 본다.
- 판정 호출이 실패하면 fail-open: 1층은 이미 통과했으므로 그 결과를 유지한다(판정기 장애가 답변 전체를 막지 않게).

제외(2차): 하이브리드 검색(BM25+RRF), cross-encoder re-ranking, 인증·멀티유저.

## 디렉터리

```
cmd/index      색인 CLI
cmd/ask        질의 CLI (스트리밍)
internal/chunk 마크다운 청킹(헤더+overlap)
internal/embed 임베딩 사이드카 클라이언트
internal/store pgvector 저장/검색
internal/llm   Claude 생성(인용 강제)
internal/guard 가드 1층: 인용 검증(규칙)
internal/judge 가드 2층: LLM-as-judge 근거 대조
internal/pipeline 온라인 경로 조립(1층 → 2층 계층 방어)
embedder/      Python 임베딩 사이드카
migrations/    pgvector 스키마
corpus/        샘플 코퍼스
```
