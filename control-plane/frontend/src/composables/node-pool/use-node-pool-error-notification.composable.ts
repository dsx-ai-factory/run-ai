/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { useQuasar } from "quasar";
import { watch } from "vue";
import { alertUtil } from "@/utils/alert.util";

export function useNodePoolErrorNotification(message: () => string | undefined) {
  const $q = useQuasar();
  watch(
    message,
    (value, _, onCleanup) => {
      if (value) onCleanup($q.notify(alertUtil.getError(value, { group: false })));
    },
    { immediate: true },
  );
}
