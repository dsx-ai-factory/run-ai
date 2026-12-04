# ModelMemoryLayout

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**TensorParallelSize** | **int64** | Number of tensor-parallel ranks. | 
**PipelineParallelSize** | **int64** | Number of pipeline stages. | 
**Status** | **string** | Estimated or unavailable. | 
**ReasonCode** | Pointer to **string** | Machine-readable reason for an unsupported layout. | [optional] 
**Reason** | Pointer to **string** | Explanation for an unsupported layout. | [optional] 
**WeightsBytes** | Pointer to **NullableInt64** | Weight storage for one rank. | [optional] 
**KvCacheBytes** | Pointer to **NullableInt64** | Key and value cache per device. | [optional] 
**WorkspaceBytes** | Pointer to **NullableInt64** | Estimated peak scratch space per device. | [optional] 
**RuntimeReserveBytes** | Pointer to **NullableInt64** | Per-device runtime reserve. | [optional] 
**CollectiveReserveBytes** | Pointer to **NullableInt64** | Per-device collective communication reserve. | [optional] 
**MinimumGpuMemoryPerDeviceBytes** | Pointer to **NullableInt64** | Estimated total capacity required on each GPU under the returned runtime assumptions. | [optional] 

## Methods

### NewModelMemoryLayout

`func NewModelMemoryLayout(tensorParallelSize int64, pipelineParallelSize int64, status string, ) *ModelMemoryLayout`

NewModelMemoryLayout instantiates a new ModelMemoryLayout object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewModelMemoryLayoutWithDefaults

`func NewModelMemoryLayoutWithDefaults() *ModelMemoryLayout`

NewModelMemoryLayoutWithDefaults instantiates a new ModelMemoryLayout object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetTensorParallelSize

`func (o *ModelMemoryLayout) GetTensorParallelSize() int64`

GetTensorParallelSize returns the TensorParallelSize field if non-nil, zero value otherwise.

### GetTensorParallelSizeOk

`func (o *ModelMemoryLayout) GetTensorParallelSizeOk() (*int64, bool)`

GetTensorParallelSizeOk returns a tuple with the TensorParallelSize field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetTensorParallelSize

`func (o *ModelMemoryLayout) SetTensorParallelSize(v int64)`

SetTensorParallelSize sets TensorParallelSize field to given value.


### GetPipelineParallelSize

`func (o *ModelMemoryLayout) GetPipelineParallelSize() int64`

GetPipelineParallelSize returns the PipelineParallelSize field if non-nil, zero value otherwise.

### GetPipelineParallelSizeOk

`func (o *ModelMemoryLayout) GetPipelineParallelSizeOk() (*int64, bool)`

GetPipelineParallelSizeOk returns a tuple with the PipelineParallelSize field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPipelineParallelSize

`func (o *ModelMemoryLayout) SetPipelineParallelSize(v int64)`

SetPipelineParallelSize sets PipelineParallelSize field to given value.


### GetStatus

`func (o *ModelMemoryLayout) GetStatus() string`

GetStatus returns the Status field if non-nil, zero value otherwise.

### GetStatusOk

`func (o *ModelMemoryLayout) GetStatusOk() (*string, bool)`

GetStatusOk returns a tuple with the Status field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStatus

`func (o *ModelMemoryLayout) SetStatus(v string)`

SetStatus sets Status field to given value.


### GetReasonCode

`func (o *ModelMemoryLayout) GetReasonCode() string`

GetReasonCode returns the ReasonCode field if non-nil, zero value otherwise.

### GetReasonCodeOk

`func (o *ModelMemoryLayout) GetReasonCodeOk() (*string, bool)`

GetReasonCodeOk returns a tuple with the ReasonCode field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReasonCode

`func (o *ModelMemoryLayout) SetReasonCode(v string)`

SetReasonCode sets ReasonCode field to given value.

### HasReasonCode

`func (o *ModelMemoryLayout) HasReasonCode() bool`

HasReasonCode returns a boolean if a field has been set.

### GetReason

`func (o *ModelMemoryLayout) GetReason() string`

GetReason returns the Reason field if non-nil, zero value otherwise.

### GetReasonOk

`func (o *ModelMemoryLayout) GetReasonOk() (*string, bool)`

GetReasonOk returns a tuple with the Reason field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReason

`func (o *ModelMemoryLayout) SetReason(v string)`

SetReason sets Reason field to given value.

### HasReason

`func (o *ModelMemoryLayout) HasReason() bool`

HasReason returns a boolean if a field has been set.

### GetWeightsBytes

`func (o *ModelMemoryLayout) GetWeightsBytes() int64`

GetWeightsBytes returns the WeightsBytes field if non-nil, zero value otherwise.

### GetWeightsBytesOk

`func (o *ModelMemoryLayout) GetWeightsBytesOk() (*int64, bool)`

GetWeightsBytesOk returns a tuple with the WeightsBytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWeightsBytes

`func (o *ModelMemoryLayout) SetWeightsBytes(v int64)`

SetWeightsBytes sets WeightsBytes field to given value.

### HasWeightsBytes

`func (o *ModelMemoryLayout) HasWeightsBytes() bool`

HasWeightsBytes returns a boolean if a field has been set.

### SetWeightsBytesNil

`func (o *ModelMemoryLayout) SetWeightsBytesNil(b bool)`

 SetWeightsBytesNil sets the value for WeightsBytes to be an explicit nil

### UnsetWeightsBytes
`func (o *ModelMemoryLayout) UnsetWeightsBytes()`

UnsetWeightsBytes ensures that no value is present for WeightsBytes, not even an explicit nil
### GetKvCacheBytes

`func (o *ModelMemoryLayout) GetKvCacheBytes() int64`

GetKvCacheBytes returns the KvCacheBytes field if non-nil, zero value otherwise.

### GetKvCacheBytesOk

`func (o *ModelMemoryLayout) GetKvCacheBytesOk() (*int64, bool)`

GetKvCacheBytesOk returns a tuple with the KvCacheBytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetKvCacheBytes

`func (o *ModelMemoryLayout) SetKvCacheBytes(v int64)`

SetKvCacheBytes sets KvCacheBytes field to given value.

### HasKvCacheBytes

`func (o *ModelMemoryLayout) HasKvCacheBytes() bool`

HasKvCacheBytes returns a boolean if a field has been set.

### SetKvCacheBytesNil

`func (o *ModelMemoryLayout) SetKvCacheBytesNil(b bool)`

 SetKvCacheBytesNil sets the value for KvCacheBytes to be an explicit nil

### UnsetKvCacheBytes
`func (o *ModelMemoryLayout) UnsetKvCacheBytes()`

UnsetKvCacheBytes ensures that no value is present for KvCacheBytes, not even an explicit nil
### GetWorkspaceBytes

`func (o *ModelMemoryLayout) GetWorkspaceBytes() int64`

GetWorkspaceBytes returns the WorkspaceBytes field if non-nil, zero value otherwise.

### GetWorkspaceBytesOk

`func (o *ModelMemoryLayout) GetWorkspaceBytesOk() (*int64, bool)`

GetWorkspaceBytesOk returns a tuple with the WorkspaceBytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkspaceBytes

`func (o *ModelMemoryLayout) SetWorkspaceBytes(v int64)`

SetWorkspaceBytes sets WorkspaceBytes field to given value.

### HasWorkspaceBytes

`func (o *ModelMemoryLayout) HasWorkspaceBytes() bool`

HasWorkspaceBytes returns a boolean if a field has been set.

### SetWorkspaceBytesNil

`func (o *ModelMemoryLayout) SetWorkspaceBytesNil(b bool)`

 SetWorkspaceBytesNil sets the value for WorkspaceBytes to be an explicit nil

### UnsetWorkspaceBytes
`func (o *ModelMemoryLayout) UnsetWorkspaceBytes()`

UnsetWorkspaceBytes ensures that no value is present for WorkspaceBytes, not even an explicit nil
### GetRuntimeReserveBytes

`func (o *ModelMemoryLayout) GetRuntimeReserveBytes() int64`

GetRuntimeReserveBytes returns the RuntimeReserveBytes field if non-nil, zero value otherwise.

### GetRuntimeReserveBytesOk

`func (o *ModelMemoryLayout) GetRuntimeReserveBytesOk() (*int64, bool)`

GetRuntimeReserveBytesOk returns a tuple with the RuntimeReserveBytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRuntimeReserveBytes

`func (o *ModelMemoryLayout) SetRuntimeReserveBytes(v int64)`

SetRuntimeReserveBytes sets RuntimeReserveBytes field to given value.

### HasRuntimeReserveBytes

`func (o *ModelMemoryLayout) HasRuntimeReserveBytes() bool`

HasRuntimeReserveBytes returns a boolean if a field has been set.

### SetRuntimeReserveBytesNil

`func (o *ModelMemoryLayout) SetRuntimeReserveBytesNil(b bool)`

 SetRuntimeReserveBytesNil sets the value for RuntimeReserveBytes to be an explicit nil

### UnsetRuntimeReserveBytes
`func (o *ModelMemoryLayout) UnsetRuntimeReserveBytes()`

UnsetRuntimeReserveBytes ensures that no value is present for RuntimeReserveBytes, not even an explicit nil
### GetCollectiveReserveBytes

`func (o *ModelMemoryLayout) GetCollectiveReserveBytes() int64`

GetCollectiveReserveBytes returns the CollectiveReserveBytes field if non-nil, zero value otherwise.

### GetCollectiveReserveBytesOk

`func (o *ModelMemoryLayout) GetCollectiveReserveBytesOk() (*int64, bool)`

GetCollectiveReserveBytesOk returns a tuple with the CollectiveReserveBytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetCollectiveReserveBytes

`func (o *ModelMemoryLayout) SetCollectiveReserveBytes(v int64)`

SetCollectiveReserveBytes sets CollectiveReserveBytes field to given value.

### HasCollectiveReserveBytes

`func (o *ModelMemoryLayout) HasCollectiveReserveBytes() bool`

HasCollectiveReserveBytes returns a boolean if a field has been set.

### SetCollectiveReserveBytesNil

`func (o *ModelMemoryLayout) SetCollectiveReserveBytesNil(b bool)`

 SetCollectiveReserveBytesNil sets the value for CollectiveReserveBytes to be an explicit nil

### UnsetCollectiveReserveBytes
`func (o *ModelMemoryLayout) UnsetCollectiveReserveBytes()`

UnsetCollectiveReserveBytes ensures that no value is present for CollectiveReserveBytes, not even an explicit nil
### GetMinimumGpuMemoryPerDeviceBytes

`func (o *ModelMemoryLayout) GetMinimumGpuMemoryPerDeviceBytes() int64`

GetMinimumGpuMemoryPerDeviceBytes returns the MinimumGpuMemoryPerDeviceBytes field if non-nil, zero value otherwise.

### GetMinimumGpuMemoryPerDeviceBytesOk

`func (o *ModelMemoryLayout) GetMinimumGpuMemoryPerDeviceBytesOk() (*int64, bool)`

GetMinimumGpuMemoryPerDeviceBytesOk returns a tuple with the MinimumGpuMemoryPerDeviceBytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMinimumGpuMemoryPerDeviceBytes

`func (o *ModelMemoryLayout) SetMinimumGpuMemoryPerDeviceBytes(v int64)`

SetMinimumGpuMemoryPerDeviceBytes sets MinimumGpuMemoryPerDeviceBytes field to given value.

### HasMinimumGpuMemoryPerDeviceBytes

`func (o *ModelMemoryLayout) HasMinimumGpuMemoryPerDeviceBytes() bool`

HasMinimumGpuMemoryPerDeviceBytes returns a boolean if a field has been set.

### SetMinimumGpuMemoryPerDeviceBytesNil

`func (o *ModelMemoryLayout) SetMinimumGpuMemoryPerDeviceBytesNil(b bool)`

 SetMinimumGpuMemoryPerDeviceBytesNil sets the value for MinimumGpuMemoryPerDeviceBytes to be an explicit nil

### UnsetMinimumGpuMemoryPerDeviceBytes
`func (o *ModelMemoryLayout) UnsetMinimumGpuMemoryPerDeviceBytes()`

UnsetMinimumGpuMemoryPerDeviceBytes ensures that no value is present for MinimumGpuMemoryPerDeviceBytes, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


