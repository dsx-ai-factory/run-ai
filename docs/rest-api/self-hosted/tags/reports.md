Reports provide data on resource consumption, such as GPU, CPU, and CPU memory, across organizational units, as a CSV file. Currently, only consumption reports are available.
For further information see, [Reports](/run-ai/self-hosted/documentation/platform-management/monitor-performance/reports).

Use the Reports endpoints to create, list, count, retrieve, download, and delete reports, and to check whether reports are available.

The endpoints are grouped as follows:

* **Report Requests** - Create a report request with a name and a start and end time. You can also add a description, filter the data by project, department, or cluster, and group it by node pool, project, department, or cluster. Delete reports one at a time or in a batch.
* **Status** - A report is processed after you create it. Retrieve the status of a report, and download the file when the status is `Ready`.
