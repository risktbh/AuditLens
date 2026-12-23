FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY web web
RUN go test ./... && CGO_ENABLED=0 go build -o /auditlens .
FROM scratch
COPY --from=build /auditlens /auditlens
USER 65532
ENV AUDIT_ADDR=:8787
EXPOSE 8787
ENTRYPOINT ["/auditlens"]
