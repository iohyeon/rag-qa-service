-- pgvector 확장 + chunks 테이블. 벡터와 출처 메타데이터를 한 테이블에 둔다.
-- VECTOR(384) 차원은 임베딩 사이드카 모델
-- (paraphrase-multilingual-MiniLM-L12-v2) 의 출력 차원과 일치해야 한다.
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS chunks (
    id           BIGSERIAL PRIMARY KEY,
    source       TEXT NOT NULL,        -- 출처 파일명 (인용 근거)
    section      TEXT,                 -- 섹션 헤더 (인용 근거)
    chunk_index  INT  NOT NULL,        -- 문서 내 조각 순번
    content      TEXT NOT NULL,        -- 원문 조각
    content_hash TEXT NOT NULL,        -- 재색인 멱등 처리용
    embedding    VECTOR(384),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (source, chunk_index)
);

-- HNSW + 코사인. 검색 연산자(<=>)와 인덱스 연산자 클래스를 일치시킨다.
CREATE INDEX IF NOT EXISTS idx_chunks_embedding
    ON chunks USING hnsw (embedding vector_cosine_ops);

CREATE INDEX IF NOT EXISTS idx_chunks_source ON chunks (source);
