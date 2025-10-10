package pdsclient

import (
	"bytes"
	"context"
	"fmt"

	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

func ExamplePDSClient_CreateRecord() {
	ctx := context.Background()
	pc := PDSClient{
		APIClient:  atclient.NewAPIClient("https://pds.example.com"),
		AccountDID: syntax.DID("did:web:example.com"),
	}

	record := map[string]any{
		"$type": "com.example.record",
		"text":  "hello world",
	}

	aturi, cstr, err := pc.CreateRecord(ctx, syntax.NSID("com.example.record"), "", record)
	if err != nil {
		panic("failed to create record: " + err.Error())
	}
	fmt.Printf("%s\t%s\n", aturi, cstr)
}

func ExamplePDSClient_UploadBlob() {
	ctx := context.Background()
	pc := PDSClient{
		APIClient:  atclient.NewAPIClient("https://pds.example.com"),
		AccountDID: syntax.DID("did:web:example.com"),
	}

	bdata := bytes.NewBuffer([]byte("text string"))

	blob, err := pc.UploadBlob(ctx, "text/plain", bdata)
	if err != nil {
		panic("failed to upload blob: " + err.Error())
	}
	fmt.Printf("%s\t%d\n", blob.Ref, blob.Size)
}
