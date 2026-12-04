# ModelMemoryRequest

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Model** | **string** | Public Hugging Face model ID or canonical Hub model URL. | 
**Revision** | Pointer to **NullableString** | Main or a full lowercase commit SHA. Defaults to main. | [optional] 
**ContextLength** | Pointer to **NullableInt64** | Tokens per sequence, including prompt and output. Defaults to the model maximum. | [optional] 
**BatchSize** | Pointer to **NullableInt64** | Concurrent sequences, from 1 through 1024. Defaults to one. | [optional] 

## Methods

### NewModelMemoryRequest

`func NewModelMemoryRequest(model string, ) *ModelMemoryRequest`

NewModelMemoryRequest instantiates a new ModelMemoryRequest object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewModelMemoryRequestWithDefaults

`func NewModelMemoryRequestWithDefaults() *ModelMemoryRequest`

NewModelMemoryRequestWithDefaults instantiates a new ModelMemoryRequest object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetModel

`func (o *ModelMemoryRequest) GetModel() string`

GetModel returns the Model field if non-nil, zero value otherwise.

### GetModelOk

`func (o *ModelMemoryRequest) GetModelOk() (*string, bool)`

GetModelOk returns a tuple with the Model field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModel

`func (o *ModelMemoryRequest) SetModel(v string)`

SetModel sets Model field to given value.


### GetRevision

`func (o *ModelMemoryRequest) GetRevision() string`

GetRevision returns the Revision field if non-nil, zero value otherwise.

### GetRevisionOk

`func (o *ModelMemoryRequest) GetRevisionOk() (*string, bool)`

GetRevisionOk returns a tuple with the Revision field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRevision

`func (o *ModelMemoryRequest) SetRevision(v string)`

SetRevision sets Revision field to given value.

### HasRevision

`func (o *ModelMemoryRequest) HasRevision() bool`

HasRevision returns a boolean if a field has been set.

### SetRevisionNil

`func (o *ModelMemoryRequest) SetRevisionNil(b bool)`

 SetRevisionNil sets the value for Revision to be an explicit nil

### UnsetRevision
`func (o *ModelMemoryRequest) UnsetRevision()`

UnsetRevision ensures that no value is present for Revision, not even an explicit nil
### GetContextLength

`func (o *ModelMemoryRequest) GetContextLength() int64`

GetContextLength returns the ContextLength field if non-nil, zero value otherwise.

### GetContextLengthOk

`func (o *ModelMemoryRequest) GetContextLengthOk() (*int64, bool)`

GetContextLengthOk returns a tuple with the ContextLength field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetContextLength

`func (o *ModelMemoryRequest) SetContextLength(v int64)`

SetContextLength sets ContextLength field to given value.

### HasContextLength

`func (o *ModelMemoryRequest) HasContextLength() bool`

HasContextLength returns a boolean if a field has been set.

### SetContextLengthNil

`func (o *ModelMemoryRequest) SetContextLengthNil(b bool)`

 SetContextLengthNil sets the value for ContextLength to be an explicit nil

### UnsetContextLength
`func (o *ModelMemoryRequest) UnsetContextLength()`

UnsetContextLength ensures that no value is present for ContextLength, not even an explicit nil
### GetBatchSize

`func (o *ModelMemoryRequest) GetBatchSize() int64`

GetBatchSize returns the BatchSize field if non-nil, zero value otherwise.

### GetBatchSizeOk

`func (o *ModelMemoryRequest) GetBatchSizeOk() (*int64, bool)`

GetBatchSizeOk returns a tuple with the BatchSize field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBatchSize

`func (o *ModelMemoryRequest) SetBatchSize(v int64)`

SetBatchSize sets BatchSize field to given value.

### HasBatchSize

`func (o *ModelMemoryRequest) HasBatchSize() bool`

HasBatchSize returns a boolean if a field has been set.

### SetBatchSizeNil

`func (o *ModelMemoryRequest) SetBatchSizeNil(b bool)`

 SetBatchSizeNil sets the value for BatchSize to be an explicit nil

### UnsetBatchSize
`func (o *ModelMemoryRequest) UnsetBatchSize()`

UnsetBatchSize ensures that no value is present for BatchSize, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


