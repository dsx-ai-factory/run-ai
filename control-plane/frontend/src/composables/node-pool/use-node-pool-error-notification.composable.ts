/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { useQuasar } from "quasar";
import { watch } from "vue";
import { alertUtil } from "@/utils/alert.util";

export function useNodePoolErrorNotification(
  message: () => string | undefined,
  { retry, canRetry }: { retry?: () => void; canRetry?: () => boolean } = {},
) {
  const $q = useQuasar();
  watch(
    [message, () => !!retry && (canRetry?.() ?? true)],
    ([message, retryAvailable], _, onCleanup) => {
      if (!message) return;
      const notification = alertUtil.getError(message, { group: false });
      if (retryAvailable && retry) {
        notification.timeout = 0;
        notification.actions = [{ label: "Retry", color: "white", handler: retry }, ...(notification.actions ?? [])];
      }
      onCleanup($q.notify(notification));
    },
    { immediate: true },
  );
}
