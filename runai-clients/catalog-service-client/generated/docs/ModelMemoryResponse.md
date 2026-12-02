# ModelMemoryResponse

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Model** | **string** |  | 
**Revision** | Pointer to **string** | Resolved Hub commit SHA, when available. | [optional] 
**Status** | **string** | Estimated when at least one layout can be sized, otherwise unavailable. | 
**EstimatorVersion** | **string** |  | 
**Runtime** | Pointer to [**NullableModelMemoryRuntime**](ModelMemoryRuntime.md) |  | [optional] 
**Layouts** | [**[]ModelMemoryLayout**](ModelMemoryLayout.md) | One result per TP size. Empty for unsupported checkpoint metadata. | 
**ReasonCode** | Pointer to **string** | Machine-readable reason for an unavailable calculation. | [optional] 
**Reason** | Pointer to **string** |  | [optional] 

## Methods

### NewModelMemoryResponse

`func NewModelMemoryResponse(model string, status string, estimatorVersion string, layouts []ModelMemoryLayout, ) *ModelMemoryResponse`

NewModelMemoryResponse instantiates a new ModelMemoryResponse object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewModelMemoryResponseWithDefaults

`func NewModelMemoryResponseWithDefaults() *ModelMemoryResponse`

NewModelMemoryResponseWithDefaults instantiates a new ModelMemoryResponse object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetModel

`func (o *ModelMemoryResponse) GetModel() string`

GetModel returns the Model field if non-nil, zero value otherwise.

### GetModelOk

`func (o *ModelMemoryResponse) GetModelOk() (*string, bool)`

GetModelOk returns a tuple with the Model field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModel

`func (o *ModelMemoryResponse) SetModel(v string)`

SetModel sets Model field to given value.


### GetRevision

`func (o *ModelMemoryResponse) GetRevision() string`

GetRevision returns the Revision field if non-nil, zero value otherwise.

### GetRevisionOk

`func (o *ModelMemoryResponse) GetRevisionOk() (*string, bool)`

GetRevisionOk returns a tuple with the Revision field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRevision

`func (o *ModelMemoryResponse) SetRevision(v string)`

SetRevision sets Revision field to given value.

### HasRevision

`func (o *ModelMemoryResponse) HasRevision() bool`

HasRevision returns a boolean if a field has been set.

### GetStatus

`func (o *ModelMemoryResponse) GetStatus() string`

GetStatus returns the Status field if non-nil, zero value otherwise.

### GetStatusOk

`func (o *ModelMemoryResponse) GetStatusOk() (*string, bool)`

GetStatusOk returns a tuple with the Status field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStatus

`func (o *ModelMemoryResponse) SetStatus(v string)`

SetStatus sets Status field to given value.


### GetEstimatorVersion

`func (o *ModelMemoryResponse) GetEstimatorVersion() string`

GetEstimatorVersion returns the EstimatorVersion field if non-nil, zero value otherwise.

### GetEstimatorVersionOk

`func (o *ModelMemoryResponse) GetEstimatorVersionOk() (*string, bool)`

GetEstimatorVersionOk returns a tuple with the EstimatorVersion field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEstimatorVersion

`func (o *ModelMemoryResponse) SetEstimatorVersion(v string)`

SetEstimatorVersion sets EstimatorVersion field to given value.


### GetRuntime

`func (o *ModelMemoryResponse) GetRuntime() ModelMemoryRuntime`

GetRuntime returns the Runtime field if non-nil, zero value otherwise.

### GetRuntimeOk

`func (o *ModelMemoryResponse) GetRuntimeOk() (*ModelMemoryRuntime, bool)`

GetRuntimeOk returns a tuple with the Runtime field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRuntime

`func (o *ModelMemoryResponse) SetRuntime(v ModelMemoryRuntime)`

SetRuntime sets Runtime field to given value.

### HasRuntime

`func (o *ModelMemoryResponse) HasRuntime() bool`

HasRuntime returns a boolean if a field has been set.

### SetRuntimeNil

`func (o *ModelMemoryResponse) SetRuntimeNil(b bool)`

 SetRuntimeNil sets the value for Runtime to be an explicit nil

### UnsetRuntime
`func (o *ModelMemoryResponse) UnsetRuntime()`

UnsetRuntime ensures that no value is present for Runtime, not even an explicit nil
### GetLayouts

`func (o *ModelMemoryResponse) GetLayouts() []ModelMemoryLayout`

GetLayouts returns the Layouts field if non-nil, zero value otherwise.

### GetLayoutsOk

`func (o *ModelMemoryResponse) GetLayoutsOk() (*[]ModelMemoryLayout, bool)`

GetLayoutsOk returns a tuple with the Layouts field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLayouts

`func (o *ModelMemoryResponse) SetLayouts(v []ModelMemoryLayout)`

SetLayouts sets Layouts field to given value.


### GetReasonCode

`func (o *ModelMemoryResponse) GetReasonCode() string`

GetReasonCode returns the ReasonCode field if non-nil, zero value otherwise.

### GetReasonCodeOk

`func (o *ModelMemoryResponse) GetReasonCodeOk() (*string, bool)`

GetReasonCodeOk returns a tuple with the ReasonCode field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReasonCode

`func (o *ModelMemoryResponse) SetReasonCode(v string)`

SetReasonCode sets ReasonCode field to given value.

### HasReasonCode

`func (o *ModelMemoryResponse) HasReasonCode() bool`

HasReasonCode returns a boolean if a field has been set.

### GetReason

`func (o *ModelMemoryResponse) GetReason() string`

GetReason returns the Reason field if non-nil, zero value otherwise.

### GetReasonOk

`func (o *ModelMemoryResponse) GetReasonOk() (*string, bool)`

GetReasonOk returns a tuple with the Reason field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReason

`func (o *ModelMemoryResponse) SetReason(v string)`

SetReason sets Reason field to given value.

### HasReason

`func (o *ModelMemoryResponse) HasReason() bool`

HasReason returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


