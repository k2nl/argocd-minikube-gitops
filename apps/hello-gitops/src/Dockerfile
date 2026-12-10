# --- build ---
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/hello-gitops .

# --- runtime : distroless, non-root ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hello-gitops /hello-gitops
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/hello-gitops"]
