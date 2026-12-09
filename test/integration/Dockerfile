FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/gx ./cmd/gx

FROM ubuntu:24.04
WORKDIR /src
COPY --from=build /out/gx /usr/local/bin/gx
COPY test/integration ./test/integration
RUN sh test/integration/setup.sh
CMD ["gx-integration-test"]
