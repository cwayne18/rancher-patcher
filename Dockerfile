# Build
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/rancher-patcher .

# Runtime
FROM registry.suse.com/bci/bci-micro:latest
COPY --from=build /out/rancher-patcher /usr/local/bin/rancher-patcher
ENTRYPOINT ["/usr/local/bin/rancher-patcher"]
