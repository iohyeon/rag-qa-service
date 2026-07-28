# rag-qa-service

마크다운 코퍼스에 대해 자연어로 묻고, **근거를 인용한 답**을 받는 RAG QA 서비스. Go 본체 + 로컬 임베딩 사이드카 + pgvector + Claude.

naive RAG 골격(임베딩 → 검색 → 생성)에 **할루시네이션 가드**를 얹은 것이 차별점이다. 답이 코퍼스에 없는 값을 지어내거나 존재하지 않는 근거를 인용하면 걸러낸다.

## 아키텍처

```
질문 ─┐
      ▼
  [Go 본체] ──HTTP──▶ [임베딩 사이드카]   Python sentence-transformers (384d, 다국어)
      │                 색인·질의 동일 모델, API 키 불필요
      ├──────────────▶ [pgvector]         HNSW / 코사인, 벡터+출처 메타데이터 한 테이블
      └──────────────▶ [Claude API]       생성(인용 강제) → [가드] 인용 검증
```

- **색인(offline)**: `## ` 헤더 기준 청킹 + overlap → 배치 임베딩 → `chunks` upsert(content_hash 로 재색인 멱등).
- **질의(online)**: 질문 임베딩 → 코사인 top-k 검색 → 번호 컨텍스트로 프롬프트 조립 → Claude 스트리밍 생성 → `[n]` 인용 검증.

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

[가드] PASS — 인용 검증 통과

[관측] 검색 38ms, 생성 1120ms
```

## 코퍼스 교체

`corpus/` 에 마크다운을 넣고 `make index` 를 다시 돌리면 된다. 저장소에는 동작 확인용 샘플만 들어 있다. 본인 블로그·노트를 색인하려면 그 폴더를 `--dir` 로 지정한다.

```bash
go run ./cmd/index --dir /path/to/your/markdown
```

## 설계 문서

이 구현의 아키텍처 결정·트레이드오프는 학습 노트 `기술 공부/AI/RAG/00. [설계] pgvector RAG QA 서비스 최소 아키텍처` 에 정리했다. 개념 근거(청킹·임베딩·HNSW·인용 가드)는 같은 폴더 01~14 노트에 있다.

## 범위와 다음 단계

포함: 색인, 코사인 검색, 인용 강제 생성, 인용 검증 가드(규칙 1층), 지연 로깅.

제외(2차): 하이브리드 검색(BM25+RRF), cross-encoder re-ranking, LLM-as-judge 자동 평가, 인증·멀티유저.

## 디렉터리

```
cmd/index      색인 CLI
cmd/ask        질의 CLI (스트리밍)
internal/chunk 마크다운 청킹(헤더+overlap)
internal/embed 임베딩 사이드카 클라이언트
internal/store pgvector 저장/검색
internal/llm   Claude 생성(인용 강제)
internal/guard 인용 검증 가드
internal/pipeline 온라인 경로 조립
embedder/      Python 임베딩 사이드카
migrations/    pgvector 스키마
corpus/        샘플 코퍼스
```
