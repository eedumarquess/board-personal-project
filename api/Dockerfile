FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /board ./cmd/board

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /board /board
EXPOSE 8080
ENTRYPOINT ["/board"]
