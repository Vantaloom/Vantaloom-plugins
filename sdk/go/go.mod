module vantaloom.dev/sdk/go

go 1.26.0

require (
	connectrpc.com/connect v1.21.1
	github.com/hashicorp/yamux v0.1.2
	github.com/klauspost/compress v1.18.0
	golang.org/x/net v0.55.0
	golang.org/x/sys v0.45.0
	google.golang.org/protobuf v1.36.12
	vantaloom.dev/proto v0.0.0
)

require (
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/planetscale/vtprotobuf v0.6.0 // indirect
	golang.org/x/text v0.37.0 // indirect
)

replace vantaloom.dev/proto => ../../proto/gen/go
