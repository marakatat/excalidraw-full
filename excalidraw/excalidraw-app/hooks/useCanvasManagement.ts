import { useState, useCallback, useEffect } from "react";

import { CaptureUpdateAction } from "@excalidraw/element";

import type { ExcalidrawImperativeAPI } from "@excalidraw/excalidraw/types";

import { AuthError } from "../data/storageAdapters/BackendStorageAdapter";

import { useAtom, currentCanvasIdAtom } from "../app-jotai";

import { CREATIONS_SIDEBAR_NAME } from "../app_constants";

import type {
  IStorageAdapter,
  CanvasMetadata,
  CanvasData,
  FolderMetadata,
} from "../data/storage";

export const useCanvasManagement = ({
  storageAdapter,
  excalidrawAPI,
  setErrorMessage,
  resetSaveStatus,
}: {
  storageAdapter: IStorageAdapter;
  excalidrawAPI: ExcalidrawImperativeAPI | null | undefined;
  setErrorMessage: (msg: string) => void;
  resetSaveStatus: () => void;
}) => {
  const [canvases, setCanvases] = useState<CanvasMetadata[]>([]);
  const [folders, setFolders] = useState<FolderMetadata[]>([]);
  const [selectedFolderId, setSelectedFolderId] = useState<string>("all");
  const [currentCanvasId, setCurrentCanvasId] = useAtom(currentCanvasIdAtom);

  const supportsFolders = Boolean(storageAdapter.listFolders);
  const supportsShare = Boolean(storageAdapter.shareCanvas);

  const refreshCanvases = useCallback(async () => {
    try {
      const [canvasList, folderList] = await Promise.all([
        storageAdapter.listCanvases(),
        storageAdapter.listFolders
          ? storageAdapter.listFolders()
          : Promise.resolve([]),
      ]);
      setCanvases(canvasList);
      setFolders(folderList);
    } catch (error) {
      console.error(error);
      setErrorMessage("Could not list your creations.");
    }
  }, [storageAdapter, setErrorMessage]);

  useEffect(() => {
    refreshCanvases();
  }, [refreshCanvases]);

  const openSidebar = excalidrawAPI?.getAppState().openSidebar;
  useEffect(() => {
    if (
      openSidebar?.name === "default" &&
      openSidebar?.tab === CREATIONS_SIDEBAR_NAME
    ) {
      refreshCanvases();
    }
  }, [openSidebar, refreshCanvases]);

  const handleCanvasSelect = useCallback(
    async (id: string) => {
      if (!excalidrawAPI) {
        return;
      }
      try {
        const canvasData = await storageAdapter.loadCanvas(id);
        if (canvasData) {
          excalidrawAPI.updateScene({ appState: { openSidebar: null } });
          excalidrawAPI.addFiles(Object.values(canvasData.files));
          excalidrawAPI.updateScene({
            elements: canvasData.elements,
            appState: canvasData.appState,
            captureUpdate: CaptureUpdateAction.NEVER,
          });
          setCurrentCanvasId(id);
          resetSaveStatus();
        }
      } catch (error) {
        setErrorMessage("Could not load the canvas.");
      }
    },
    [
      storageAdapter,
      excalidrawAPI,
      setErrorMessage,
      setCurrentCanvasId,
      resetSaveStatus,
    ],
  );

  const handleCanvasDelete = useCallback(
    async (id: string) => {
      if (window.confirm("Are you sure you want to delete this canvas?")) {
        try {
          await storageAdapter.deleteCanvas(id);
          if (currentCanvasId === id) {
            setCurrentCanvasId(null);
            excalidrawAPI?.resetScene();
            resetSaveStatus();
          }
          await refreshCanvases();
        } catch (error: any) {
          if (error instanceof AuthError) {
            setErrorMessage("Please sign in to delete this canvas.");
          } else {
            setErrorMessage("Could not delete the canvas.");
          }
        }
      }
    },
    [
      storageAdapter,
      refreshCanvases,
      setErrorMessage,
      currentCanvasId,
      setCurrentCanvasId,
      excalidrawAPI,
      resetSaveStatus,
    ],
  );

  const handleCanvasCreate = useCallback(
    async (newName: string) => {
      if (!excalidrawAPI) {
        return;
      }
      try {
        const appState = { ...excalidrawAPI.getAppState(), name: newName };
        const folderId =
          selectedFolderId !== "all" && selectedFolderId !== "unfiled"
            ? selectedFolderId
            : null;
        const newCanvasData = {
          elements: [],
          appState,
          files: {},
          folderId,
        };
        const createdCanvas = await storageAdapter.createCanvas(
          newCanvasData as CanvasData,
        );
        await refreshCanvases();
        excalidrawAPI.resetScene();
        excalidrawAPI.updateScene({ appState: { name: newName } });
        setCurrentCanvasId(createdCanvas.id);
      } catch (error: any) {
        if (error instanceof AuthError) {
          setErrorMessage("Please sign in to create a new canvas.");
        } else {
          setErrorMessage("Could not create new canvas.");
        }
      }
    },
    [
      excalidrawAPI,
      storageAdapter,
      refreshCanvases,
      setErrorMessage,
      setCurrentCanvasId,
      selectedFolderId,
    ],
  );

  const handleCanvasRename = useCallback(
    async (id: string, newName: string) => {
      try {
        await storageAdapter.renameCanvas(id, newName);
        await refreshCanvases();
        if (excalidrawAPI && currentCanvasId === id) {
          excalidrawAPI.updateScene({ appState: { name: newName } });
        }
      } catch (error: any) {
        if (error instanceof AuthError) {
          setErrorMessage("Please sign in to rename this canvas.");
        } else {
          setErrorMessage("Could not rename the canvas.");
        }
      }
    },
    [
      storageAdapter,
      refreshCanvases,
      setErrorMessage,
      excalidrawAPI,
      currentCanvasId,
    ],
  );

  const handleCanvasSaveAs = useCallback(
    async (newName: string) => {
      if (!excalidrawAPI) {
        return;
      }
      try {
        const appState = { ...excalidrawAPI.getAppState(), name: newName };
        const elements = excalidrawAPI.getSceneElements();
        const files = excalidrawAPI.getFiles();
        const folderId =
          selectedFolderId !== "all" && selectedFolderId !== "unfiled"
            ? selectedFolderId
            : null;

        const newCanvasData = {
          elements,
          appState,
          files,
          folderId,
        };
        const createdCanvas = await storageAdapter.createCanvas(
          newCanvasData as CanvasData,
        );
        await refreshCanvases();
        setCurrentCanvasId(createdCanvas.id);
      } catch (error: any) {
        if (error instanceof AuthError) {
          setErrorMessage("Please sign in to save as a new canvas.");
        } else {
          setErrorMessage("Could not save as new canvas.");
        }
      }
    },
    [
      excalidrawAPI,
      storageAdapter,
      refreshCanvases,
      setErrorMessage,
      setCurrentCanvasId,
      selectedFolderId,
    ],
  );

  const handleFolderCreate = useCallback(
    async (name: string) => {
      if (!storageAdapter.createFolder || !name.trim()) {
        return;
      }
      try {
        const folder = await storageAdapter.createFolder(name.trim());
        await refreshCanvases();
        setSelectedFolderId(folder.id);
      } catch (error) {
        console.error(error);
        setErrorMessage("Could not create folder.");
      }
    },
    [storageAdapter, refreshCanvases, setErrorMessage],
  );

  const handleFolderDelete = useCallback(
    async (id: string) => {
      if (!storageAdapter.deleteFolder) {
        return;
      }
      if (
        !window.confirm(
          "Delete this folder? Canvases inside will become unfiled.",
        )
      ) {
        return;
      }
      try {
        await storageAdapter.deleteFolder(id);
        if (selectedFolderId === id) {
          setSelectedFolderId("all");
        }
        await refreshCanvases();
      } catch (error) {
        console.error(error);
        setErrorMessage("Could not delete folder.");
      }
    },
    [storageAdapter, selectedFolderId, refreshCanvases, setErrorMessage],
  );

  const handleCanvasMoveToFolder = useCallback(
    async (canvasId: string, folderId: string | null) => {
      if (!storageAdapter.moveCanvasToFolder) {
        return;
      }
      try {
        await storageAdapter.moveCanvasToFolder(canvasId, folderId);
        await refreshCanvases();
      } catch (error) {
        console.error(error);
        setErrorMessage("Could not move canvas to folder.");
      }
    },
    [storageAdapter, refreshCanvases, setErrorMessage],
  );

  const handleCanvasShare = useCallback(
    async (canvas: CanvasMetadata) => {
      if (!storageAdapter.shareCanvas) {
        return;
      }
      try {
        const nextPublic = !canvas.isPublic;
        const res = await storageAdapter.shareCanvas(canvas.id, nextPublic);
        await refreshCanvases();
        if (res.isPublic && res.shareId) {
          const shareUrl = `${window.location.origin}/?share=${encodeURIComponent(res.shareId)}`;
          try {
            await navigator.clipboard.writeText(shareUrl);
            excalidrawAPI?.setToast({
              message: "Public share link copied to clipboard!",
            });
          } catch {
            window.prompt("Public share link:", shareUrl);
          }
        } else {
          excalidrawAPI?.setToast({
            message: "Public sharing disabled for this canvas.",
          });
        }
      } catch (error) {
        console.error(error);
        setErrorMessage("Could not update share status.");
      }
    },
    [storageAdapter, refreshCanvases, excalidrawAPI, setErrorMessage],
  );

  return {
    canvases,
    folders,
    selectedFolderId,
    setSelectedFolderId,
    supportsFolders,
    supportsShare,
    handleCanvasSelect,
    handleCanvasDelete,
    handleCanvasCreate,
    handleCanvasRename,
    handleCanvasSaveAs,
    handleFolderCreate,
    handleFolderDelete,
    handleCanvasMoveToFolder,
    handleCanvasShare,
    refreshCanvases,
  };
};
