import { setupIonicReact } from "@ionic/react";
import "@ionic/react/css/core.css";
import "@ionic/react/css/normalize.css";
import "@ionic/react/css/structure.css";
import "@ionic/react/css/typography.css";
import "@ionic/react/css/text-alignment.css";
import "@ionic/react/css/padding.css";
import "@ionic/react/css/flex-utils.css";
import "@ionic/react/css/palettes/dark.class.css";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { registerSW } from "virtual:pwa-register";
import { ApiProvider } from "./api/ApiProvider.tsx";
import { App } from "./App.tsx";
import { BrowserRecordingQueueProvider } from "./recording/RecordingQueueProvider.tsx";
import { startTheme } from "./theme/theme.ts";
import "./theme/variables.css";

setupIonicReact({ mode: "ios" });
startTheme();
registerSW({ immediate: true });

const queryClient = new QueryClient();
const container = document.getElementById("root");
if (container === null) {
  throw new Error("the page has no #root element");
}

createRoot(container).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ApiProvider>
        <BrowserRecordingQueueProvider>
          <App />
        </BrowserRecordingQueueProvider>
      </ApiProvider>
    </QueryClientProvider>
  </StrictMode>,
);
