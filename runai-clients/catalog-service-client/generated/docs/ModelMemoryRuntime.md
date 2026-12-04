# ModelMemoryRuntime

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**ContextLength** | **int64** | Tokens per sequence. | 
**BatchSize** | **int64** | Concurrent sequences. | 
**Execution** | **string** | Execution mode. | 
**KvCacheBytesPerElement** | **int64** | Bytes per KV element. | 
**MaxNumBatchedTokens** | **int64** | Prefill token budget. | 
**KvBlockTokens** | **int64** | Tokens per KV block. | 
**GpuMemoryUtilization** | **float64** | Fraction of device capacity available for serving. | 
**ExpertParallelSize** | **int64** | Expert parallel group size. | 
**NativeCheckpointPrecision** | **bool** | Weights retain native storage precision. | 

## Methods

### NewModelMemoryRuntime

`func NewModelMemoryRuntime(contextLength int64, batchSize int64, execution string, kvCacheBytesPerElement int64, maxNumBatchedTokens int64, kvBlockTokens int64, gpuMemoryUtilization float64, expertParallelSize int64, nativeCheckpointPrecision bool, ) *ModelMemoryRuntime`

NewModelMemoryRuntime instantiates a new ModelMemoryRuntime object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewModelMemoryRuntimeWithDefaults

`func NewModelMemoryRuntimeWithDefaults() *ModelMemoryRuntime`

NewModelMemoryRuntimeWithDefaults instantiates a new ModelMemoryRuntime object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetContextLength

`func (o *ModelMemoryRuntime) GetContextLength() int64`

GetContextLength returns the ContextLength field if non-nil, zero value otherwise.

### GetContextLengthOk

`func (o *ModelMemoryRuntime) GetContextLengthOk() (*int64, bool)`

GetContextLengthOk returns a tuple with the ContextLength field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetContextLength

`func (o *ModelMemoryRuntime) SetContextLength(v int64)`

SetContextLength sets ContextLength field to given value.


### GetBatchSize

`func (o *ModelMemoryRuntime) GetBatchSize() int64`

GetBatchSize returns the BatchSize field if non-nil, zero value otherwise.

### GetBatchSizeOk

`func (o *ModelMemoryRuntime) GetBatchSizeOk() (*int64, bool)`

GetBatchSizeOk returns a tuple with the BatchSize field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBatchSize

`func (o *ModelMemoryRuntime) SetBatchSize(v int64)`

SetBatchSize sets BatchSize field to given value.


### GetExecution

`func (o *ModelMemoryRuntime) GetExecution() string`

GetExecution returns the Execution field if non-nil, zero value otherwise.

### GetExecutionOk

`func (o *ModelMemoryRuntime) GetExecutionOk() (*string, bool)`

GetExecutionOk returns a tuple with the Execution field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetExecution

`func (o *ModelMemoryRuntime) SetExecution(v string)`

SetExecution sets Execution field to given value.


### GetKvCacheBytesPerElement

`func (o *ModelMemoryRuntime) GetKvCacheBytesPerElement() int64`

GetKvCacheBytesPerElement returns the KvCacheBytesPerElement field if non-nil, zero value otherwise.

### GetKvCacheBytesPerElementOk

`func (o *ModelMemoryRuntime) GetKvCacheBytesPerElementOk() (*int64, bool)`

GetKvCacheBytesPerElementOk returns a tuple with the KvCacheBytesPerElement field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetKvCacheBytesPerElement

`func (o *ModelMemoryRuntime) SetKvCacheBytesPerElement(v int64)`

SetKvCacheBytesPerElement sets KvCacheBytesPerElement field to given value.


### GetMaxNumBatchedTokens

`func (o *ModelMemoryRuntime) GetMaxNumBatchedTokens() int64`

GetMaxNumBatchedTokens returns the MaxNumBatchedTokens field if non-nil, zero value otherwise.

### GetMaxNumBatchedTokensOk

`func (o *ModelMemoryRuntime) GetMaxNumBatchedTokensOk() (*int64, bool)`

GetMaxNumBatchedTokensOk returns a tuple with the MaxNumBatchedTokens field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMaxNumBatchedTokens

`func (o *ModelMemoryRuntime) SetMaxNumBatchedTokens(v int64)`

SetMaxNumBatchedTokens sets MaxNumBatchedTokens field to given value.


### GetKvBlockTokens

`func (o *ModelMemoryRuntime) GetKvBlockTokens() int64`

GetKvBlockTokens returns the KvBlockTokens field if non-nil, zero value otherwise.

### GetKvBlockTokensOk

`func (o *ModelMemoryRuntime) GetKvBlockTokensOk() (*int64, bool)`

GetKvBlockTokensOk returns a tuple with the KvBlockTokens field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetKvBlockTokens

`func (o *ModelMemoryRuntime) SetKvBlockTokens(v int64)`

SetKvBlockTokens sets KvBlockTokens field to given value.


### GetGpuMemoryUtilization

`func (o *ModelMemoryRuntime) GetGpuMemoryUtilization() float64`

GetGpuMemoryUtilization returns the GpuMemoryUtilization field if non-nil, zero value otherwise.

### GetGpuMemoryUtilizationOk

`func (o *ModelMemoryRuntime) GetGpuMemoryUtilizationOk() (*float64, bool)`

GetGpuMemoryUtilizationOk returns a tuple with the GpuMemoryUtilization field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetGpuMemoryUtilization

`func (o *ModelMemoryRuntime) SetGpuMemoryUtilization(v float64)`

SetGpuMemoryUtilization sets GpuMemoryUtilization field to given value.


### GetExpertParallelSize

`func (o *ModelMemoryRuntime) GetExpertParallelSize() int64`

GetExpertParallelSize returns the ExpertParallelSize field if non-nil, zero value otherwise.

### GetExpertParallelSizeOk

`func (o *ModelMemoryRuntime) GetExpertParallelSizeOk() (*int64, bool)`

GetExpertParallelSizeOk returns a tuple with the ExpertParallelSize field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetExpertParallelSize

`func (o *ModelMemoryRuntime) SetExpertParallelSize(v int64)`

SetExpertParallelSize sets ExpertParallelSize field to given value.


### GetNativeCheckpointPrecision

`func (o *ModelMemoryRuntime) GetNativeCheckpointPrecision() bool`

GetNativeCheckpointPrecision returns the NativeCheckpointPrecision field if non-nil, zero value otherwise.

### GetNativeCheckpointPrecisionOk

`func (o *ModelMemoryRuntime) GetNativeCheckpointPrecisionOk() (*bool, bool)`

GetNativeCheckpointPrecisionOk returns a tuple with the NativeCheckpointPrecision field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNativeCheckpointPrecision

`func (o *ModelMemoryRuntime) SetNativeCheckpointPrecision(v bool)`

SetNativeCheckpointPrecision sets NativeCheckpointPrecision field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


