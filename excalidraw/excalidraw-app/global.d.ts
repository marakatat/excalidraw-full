import "@excalidraw/excalidraw/global";
import "@excalidraw/excalidraw/css";

interface RuntimeExcalidrawConfig {
  supabaseUrl?: string;
  supabaseAnonKey?: string;
  storageType?: string;
}

declare global {
  interface Window {
    __EXCALIDRAW_SHA__: string | undefined;
    __EXCALIDRAW_CONFIG__?: RuntimeExcalidrawConfig;
  }
}
