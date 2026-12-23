import { useEffect, useState } from "react";

/** Free space under which the User is warned before recording: 100 MB. */
export const lowStorageBytes = 100 * 1024 * 1024;

export interface StorageSource {
  estimate(): Promise<StorageEstimate>;
}

/** Whether an estimate shows less than 100 MB free. An estimate that does not say is not low. */
export function isStorageLow(estimate: StorageEstimate): boolean {
  if (estimate.quota === undefined || estimate.usage === undefined) {
    return false;
  }
  return estimate.quota - estimate.usage < lowStorageBytes;
}

function browserStorage(): StorageSource | undefined {
  return "storage" in navigator ? navigator.storage : undefined;
}

/** True once the browser reports under 100 MB free. A browser that cannot tell never blocks recording. */
export function useLowStorage(storage: StorageSource | undefined = browserStorage()): boolean {
  const [low, setLow] = useState(false);
  useEffect(() => {
    if (storage === undefined) {
      return;
    }
    let current = true;
    storage.estimate().then(
      (estimate) => {
        if (current) {
          setLow(isStorageLow(estimate));
        }
      },
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [storage]);
  return low;
}
