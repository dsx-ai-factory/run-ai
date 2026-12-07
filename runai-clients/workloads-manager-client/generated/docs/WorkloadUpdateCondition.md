# WorkloadUpdateCondition

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Type** | **string** |  | 
**Status** | **string** |  | 
**ObservedGeneration** | **int64** |  | 
**LastTransitionTime** | **time.Time** |  | 
**Reason** | **string** |  | 
**Message** | **string** |  | 

## Methods

### NewWorkloadUpdateCondition

`func NewWorkloadUpdateCondition(type_ string, status string, observedGeneration int64, lastTransitionTime time.Time, reason string, message string, ) *WorkloadUpdateCondition`

NewWorkloadUpdateCondition instantiates a new WorkloadUpdateCondition object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadUpdateConditionWithDefaults

`func NewWorkloadUpdateConditionWithDefaults() *WorkloadUpdateCondition`

NewWorkloadUpdateConditionWithDefaults instantiates a new WorkloadUpdateCondition object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetType

`func (o *WorkloadUpdateCondition) GetType() string`

GetType returns the Type field if non-nil, zero value otherwise.

### GetTypeOk

`func (o *WorkloadUpdateCondition) GetTypeOk() (*string, bool)`

GetTypeOk returns a tuple with the Type field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetType

`func (o *WorkloadUpdateCondition) SetType(v string)`

SetType sets Type field to given value.


### GetStatus

`func (o *WorkloadUpdateCondition) GetStatus() string`

GetStatus returns the Status field if non-nil, zero value otherwise.

### GetStatusOk

`func (o *WorkloadUpdateCondition) GetStatusOk() (*string, bool)`

GetStatusOk returns a tuple with the Status field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStatus

`func (o *WorkloadUpdateCondition) SetStatus(v string)`

SetStatus sets Status field to given value.


### GetObservedGeneration

`func (o *WorkloadUpdateCondition) GetObservedGeneration() int64`

GetObservedGeneration returns the ObservedGeneration field if non-nil, zero value otherwise.

### GetObservedGenerationOk

`func (o *WorkloadUpdateCondition) GetObservedGenerationOk() (*int64, bool)`

GetObservedGenerationOk returns a tuple with the ObservedGeneration field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetObservedGeneration

`func (o *WorkloadUpdateCondition) SetObservedGeneration(v int64)`

SetObservedGeneration sets ObservedGeneration field to given value.


### GetLastTransitionTime

`func (o *WorkloadUpdateCondition) GetLastTransitionTime() time.Time`

GetLastTransitionTime returns the LastTransitionTime field if non-nil, zero value otherwise.

### GetLastTransitionTimeOk

`func (o *WorkloadUpdateCondition) GetLastTransitionTimeOk() (*time.Time, bool)`

GetLastTransitionTimeOk returns a tuple with the LastTransitionTime field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastTransitionTime

`func (o *WorkloadUpdateCondition) SetLastTransitionTime(v time.Time)`

SetLastTransitionTime sets LastTransitionTime field to given value.


### GetReason

`func (o *WorkloadUpdateCondition) GetReason() string`

GetReason returns the Reason field if non-nil, zero value otherwise.

### GetReasonOk

`func (o *WorkloadUpdateCondition) GetReasonOk() (*string, bool)`

GetReasonOk returns a tuple with the Reason field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReason

`func (o *WorkloadUpdateCondition) SetReason(v string)`

SetReason sets Reason field to given value.


### GetMessage

`func (o *WorkloadUpdateCondition) GetMessage() string`

GetMessage returns the Message field if non-nil, zero value otherwise.

### GetMessageOk

`func (o *WorkloadUpdateCondition) GetMessageOk() (*string, bool)`

GetMessageOk returns a tuple with the Message field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMessage

`func (o *WorkloadUpdateCondition) SetMessage(v string)`

SetMessage sets Message field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


