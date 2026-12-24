# WorkloadUpdateReportEntry

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**WorkloadId** | **string** |  |
**Result** | [**WorkloadUpdateReport**](WorkloadUpdateReport.md) |  |

## Methods

### NewWorkloadUpdateReportEntry

`func NewWorkloadUpdateReportEntry(workloadId string, result WorkloadUpdateReport, ) *WorkloadUpdateReportEntry`

NewWorkloadUpdateReportEntry instantiates a new WorkloadUpdateReportEntry object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadUpdateReportEntryWithDefaults

`func NewWorkloadUpdateReportEntryWithDefaults() *WorkloadUpdateReportEntry`

NewWorkloadUpdateReportEntryWithDefaults instantiates a new WorkloadUpdateReportEntry object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetWorkloadId

`func (o *WorkloadUpdateReportEntry) GetWorkloadId() string`

GetWorkloadId returns the WorkloadId field if non-nil, zero value otherwise.

### GetWorkloadIdOk

`func (o *WorkloadUpdateReportEntry) GetWorkloadIdOk() (*string, bool)`

GetWorkloadIdOk returns a tuple with the WorkloadId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkloadId

`func (o *WorkloadUpdateReportEntry) SetWorkloadId(v string)`

SetWorkloadId sets WorkloadId field to given value.


### GetResult

`func (o *WorkloadUpdateReportEntry) GetResult() WorkloadUpdateReport`

GetResult returns the Result field if non-nil, zero value otherwise.

### GetResultOk

`func (o *WorkloadUpdateReportEntry) GetResultOk() (*WorkloadUpdateReport, bool)`

GetResultOk returns a tuple with the Result field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetResult

`func (o *WorkloadUpdateReportEntry) SetResult(v WorkloadUpdateReport)`

SetResult sets Result field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
