# SubmissionWarning

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Code** | **string** | GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS means the selected project pools have no node with the requested model label. GPU_INVENTORY_UNAVAILABLE means inventory could not verify the request, including a resource requested without a model. | 
**Field** | **string** | Path to the workload request field that triggered the warning. | 
**Message** | **string** | Human-readable explanation of the warning. | 

## Methods

### NewSubmissionWarning

`func NewSubmissionWarning(code string, field string, message string, ) *SubmissionWarning`

NewSubmissionWarning instantiates a new SubmissionWarning object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewSubmissionWarningWithDefaults

`func NewSubmissionWarningWithDefaults() *SubmissionWarning`

NewSubmissionWarningWithDefaults instantiates a new SubmissionWarning object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetCode

`func (o *SubmissionWarning) GetCode() string`

GetCode returns the Code field if non-nil, zero value otherwise.

### GetCodeOk

`func (o *SubmissionWarning) GetCodeOk() (*string, bool)`

GetCodeOk returns a tuple with the Code field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetCode

`func (o *SubmissionWarning) SetCode(v string)`

SetCode sets Code field to given value.


### GetField

`func (o *SubmissionWarning) GetField() string`

GetField returns the Field field if non-nil, zero value otherwise.

### GetFieldOk

`func (o *SubmissionWarning) GetFieldOk() (*string, bool)`

GetFieldOk returns a tuple with the Field field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetField

`func (o *SubmissionWarning) SetField(v string)`

SetField sets Field field to given value.


### GetMessage

`func (o *SubmissionWarning) GetMessage() string`

GetMessage returns the Message field if non-nil, zero value otherwise.

### GetMessageOk

`func (o *SubmissionWarning) GetMessageOk() (*string, bool)`

GetMessageOk returns a tuple with the Message field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMessage

`func (o *SubmissionWarning) SetMessage(v string)`

SetMessage sets Message field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


