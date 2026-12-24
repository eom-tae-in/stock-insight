FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .

FROM alpine:3.25.1
RUN adduser -D -H -u 10001 app
COPY --from=build /app /app
# 배포할 때 Flyway가 이 이미지에 든 파일을 적용한다. 코드와 DB 변경의 버전이 늘 같다.
COPY migrations /migrations
USER 10001
EXPOSE 8080
ENTRYPOINT ["/app"]
