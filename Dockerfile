# aigovern CLI and sandbox
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/aigovern ./cmd/aigovern

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/aigovern /aigovern
ENTRYPOINT ["/aigovern"]
