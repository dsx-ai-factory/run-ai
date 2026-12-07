# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

FROM scratch

LABEL name="Run:ai Workflow Wrapper"
LABEL vendor="NVIDIA"
LABEL description="Experimental hello-world workflow task wrapper"

ARG TARGETARCH
COPY --chmod=0555 bin/workflow-wrapper-${TARGETARCH} /runai-wrapper
COPY licenses /licenses
COPY NOTICE /NOTICE

USER 65532:65532
ENTRYPOINT ["/runai-wrapper"]
