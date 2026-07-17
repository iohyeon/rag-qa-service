.PHONY: up down tidy index ask health logs

# pgvector + 임베딩 사이드카 기동
up:
	docker compose up -d --build

down:
	docker compose down

# 사이드카 준비 확인(모델 로딩 완료 시 dim 을 반환)
health:
	curl -s http://localhost:18080/health

tidy:
	go mod tidy

# corpus 색인
index: tidy
	go run ./cmd/index --dir ./corpus

# 질문. 예: make ask Q="분산락 TTL이 트랜잭션보다 먼저 만료되면?"
ask:
	go run ./cmd/ask "$(Q)"

logs:
	docker compose logs -f
