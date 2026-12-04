# \ModelMemoryAPI

All URIs are relative to *http://localhost:8080*

Method | HTTP request | Description
------------- | ------------- | -------------
[**CalculateModelMemory**](ModelMemoryAPI.md#CalculateModelMemory) | **Post** /api/v1/catalog/right-sizing/estimate | Calculate per-GPU inference memory for a Hugging Face model.



## CalculateModelMemory

> ModelMemoryResponse CalculateModelMemory(ctx).ModelMemoryRequest(modelMemoryRequest).Execute()

Calculate per-GPU inference memory for a Hugging Face model.



### Example

```go
package main

import (
	"context"
	"fmt"
	"os"
	openapiclient "github.com/dsx-ai-factory/run-ai/runai-clients/catalog-service-client"
)

func main() {
	modelMemoryRequest := *openapiclient.NewModelMemoryRequest("openai/gpt-oss-120b") // ModelMemoryRequest | 

	configuration := openapiclient.NewConfiguration()
	apiClient := openapiclient.NewAPIClient(configuration)
	resp, r, err := apiClient.ModelMemoryAPI.CalculateModelMemory(context.Background()).ModelMemoryRequest(modelMemoryRequest).Execute()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error when calling `ModelMemoryAPI.CalculateModelMemory``: %v\n", err)
		fmt.Fprintf(os.Stderr, "Full HTTP response: %v\n", r)
	}
	// response from `CalculateModelMemory`: ModelMemoryResponse
	fmt.Fprintf(os.Stdout, "Response from `ModelMemoryAPI.CalculateModelMemory`: %v\n", resp)
}
```

### Path Parameters



### Other Parameters

Other parameters are passed through a pointer to a apiCalculateModelMemoryRequest struct via the builder pattern


Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **modelMemoryRequest** | [**ModelMemoryRequest**](ModelMemoryRequest.md) |  | 

### Return type

[**ModelMemoryResponse**](ModelMemoryResponse.md)

### Authorization

[bearerAuth](../README.md#bearerAuth)

### HTTP request headers

- **Content-Type**: application/json
- **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints)
[[Back to Model list]](../README.md#documentation-for-models)
[[Back to README]](../README.md)

