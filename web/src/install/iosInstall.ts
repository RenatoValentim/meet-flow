export interface DeviceFacts {
  userAgent: string;
  platform: string;
  maxTouchPoints: number;
  standalone: boolean;
  displayModeStandalone: boolean;
}

/** Whether the device is an iPhone or iPad whose browser tab is not the installed Home Screen app. */
export function needsIosInstall(device: DeviceFacts): boolean {
  const iosDevice = /iPhone|iPad|iPod/.test(device.userAgent) || (device.platform === "MacIntel" && device.maxTouchPoints > 1);
  return iosDevice && !device.standalone && !device.displayModeStandalone;
}

export function currentDeviceNeedsIosInstall(): boolean {
  const navigatorWithStandalone = navigator as Navigator & { standalone?: boolean };
  return needsIosInstall({
    userAgent: navigator.userAgent,
    platform: navigator.platform,
    maxTouchPoints: navigator.maxTouchPoints,
    standalone: navigatorWithStandalone.standalone === true,
    displayModeStandalone: typeof window.matchMedia === "function" && window.matchMedia("(display-mode: standalone)").matches,
  });
}
