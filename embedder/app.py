"""임베딩 사이드카.

Go 본체가 색인/질의 시점에 HTTP로 텍스트를 보내면 sentence-transformers로
벡터를 만들어 돌려준다. 색인과 질의가 동일 모델을 쓰도록 여기 한 곳에서만 임베딩한다.
normalize_embeddings=True 로 단위 벡터를 내보내 코사인 거리와 결이 맞는다.
"""

from fastapi import FastAPI
from pydantic import BaseModel
from sentence_transformers import SentenceTransformer

# 다국어(한국어 포함) 모델. 출력 384차원 = migrations 의 VECTOR(384) 와 일치.
MODEL_NAME = "sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2"
model = SentenceTransformer(MODEL_NAME)

app = FastAPI()


class EmbedRequest(BaseModel):
    texts: list[str]


class EmbedResponse(BaseModel):
    embeddings: list[list[float]]


@app.post("/embed", response_model=EmbedResponse)
def embed(req: EmbedRequest) -> EmbedResponse:
    vectors = model.encode(req.texts, normalize_embeddings=True)
    return EmbedResponse(embeddings=[v.tolist() for v in vectors])


@app.get("/health")
def health() -> dict:
    return {"status": "ok", "model": MODEL_NAME,
            "dim": model.get_sentence_embedding_dimension()}
