AI applications represent a high-level logical grouping of all Kubernetes resources (workloads, services, ConfigMaps, etc.) that together deliver a functional AI solution, such as a Retrieval-Augmented Generation (RAG) system or an image classification service.
AI applications are deployed with Helm charts into an NVIDIA Run:ai project. Upload the packaged chart as a .tgz archive, then reference it by `chartId` when creating an AI application. NVIDIA Run:ai groups the related workloads and resources into one AI application, and shows resource consumption, status, and health at the AI application level.
For further information see, [Introduction to AI Applications](/run-ai/self-hosted/documentation/ai-applications/introduction-to-ai-applications).

Use the AI Applications endpoints to create, list, count, retrieve, and delete AI applications, and to upload a Helm chart archive (.tgz).
