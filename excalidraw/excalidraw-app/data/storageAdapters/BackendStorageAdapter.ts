import { nanoid } from "nanoid";

import { dehydrateCanvasData, hydrateCanvasData } from "../storage";
import { getSupabaseAccessToken } from "../supabaseClient";
import { generateThumbnail } from "../thumbnail";

import type {
  CanvasData,
  CanvasMetadata,
  FolderMetadata,
  IStorageAdapter,
} from "../storage";

export class AuthError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "AuthError";
  }
}

const API_BASE_URL = "/api/v2/kv";
const FOLDERS_API_URL = "/api/v2/folders";
const SHARED_API_URL = "/api/v2/shared";

const getAuthHeaders = async () => {
  const token = await getSupabaseAccessToken();
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  return headers;
};

export const loadSharedCanvas = async (
  shareId: string,
): Promise<CanvasData | null> => {
  const response = await fetch(
    `${SHARED_API_URL}/${encodeURIComponent(shareId)}`,
    { method: "GET" },
  );
  if (response.status === 404) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`Failed to load shared canvas: ${response.statusText}`);
  }
  const rawData = await response.json();
  return hydrateCanvasData(rawData);
};

export class BackendStorageAdapter implements IStorageAdapter {
  async listCanvases(): Promise<CanvasMetadata[]> {
    const token = await getSupabaseAccessToken();
    if (!token) {
      return [];
    }

    const response = await fetch(API_BASE_URL, {
      method: "GET",
      headers: await getAuthHeaders(),
    });
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        return [];
      }
      throw new Error(`Failed to list canvases: ${response.statusText}`);
    }
    const canvases: CanvasMetadata[] = await response.json();
    return canvases;
  }

  async loadCanvas(id: string): Promise<CanvasData | null> {
    const response = await fetch(`${API_BASE_URL}/${encodeURIComponent(id)}`, {
      method: "GET",
      headers: await getAuthHeaders(),
    });
    if (response.status === 404) {
      return null;
    }
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to load canvas: ${response.statusText}`);
    }
    const rawData = await response.json();
    return hydrateCanvasData(rawData);
  }

  async saveCanvas(id: string, data: CanvasData): Promise<void> {
    let dataForUpload: CanvasData;
    if (data.thumbnail) {
      dataForUpload = data;
    } else {
      const thumbnail = await generateThumbnail(
        data.elements,
        data.appState,
        data.files,
      );
      dataForUpload = {
        ...data,
        thumbnail: data.elements.length > 0 ? thumbnail : undefined,
      };
    }
    const saveData = dehydrateCanvasData(dataForUpload);

    const response = await fetch(`${API_BASE_URL}/${encodeURIComponent(id)}`, {
      method: "PUT",
      headers: await getAuthHeaders(),
      body: JSON.stringify(saveData),
    });
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to save canvas: ${response.statusText}`);
    }
  }

  async createCanvas(data: CanvasData): Promise<CanvasMetadata> {
    const newId = nanoid();
    const token = await getSupabaseAccessToken();
    if (!token) {
      throw new AuthError("Authentication token not found.");
    }
    const thumbnail = await generateThumbnail(
      data.elements,
      data.appState,
      data.files,
    );
    const dataWithThumbnail: CanvasData = {
      ...data,
      thumbnail: data.elements.length > 0 ? thumbnail : undefined,
    };

    await this.saveCanvas(newId, dataWithThumbnail);
    return {
      id: newId,
      name: data.appState?.name || "Untitled",
      folderId: data.folderId ?? null,
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
      thumbnail: dataWithThumbnail.thumbnail,
    };
  }

  async deleteCanvas(id: string): Promise<void> {
    const response = await fetch(`${API_BASE_URL}/${encodeURIComponent(id)}`, {
      method: "DELETE",
      headers: await getAuthHeaders(),
    });
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to delete canvas: ${response.statusText}`);
    }
  }

  async renameCanvas(id: string, newName: string): Promise<void> {
    const canvasData = await this.loadCanvas(id);
    if (!canvasData) {
      throw new Error("Canvas not found, cannot rename.");
    }

    const updatedData: CanvasData = {
      ...canvasData,
      appState: {
        ...canvasData.appState,
        name: newName,
      },
    };

    await this.saveCanvas(id, updatedData);
  }

  async listFolders(): Promise<FolderMetadata[]> {
    const token = await getSupabaseAccessToken();
    if (!token) {
      return [];
    }
    const response = await fetch(FOLDERS_API_URL, {
      method: "GET",
      headers: await getAuthHeaders(),
    });
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        return [];
      }
      throw new Error(`Failed to list folders: ${response.statusText}`);
    }
    return response.json();
  }

  async createFolder(name: string): Promise<FolderMetadata> {
    const response = await fetch(FOLDERS_API_URL, {
      method: "POST",
      headers: await getAuthHeaders(),
      body: JSON.stringify({ name }),
    });
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to create folder: ${response.statusText}`);
    }
    return response.json();
  }

  async renameFolder(id: string, name: string): Promise<FolderMetadata> {
    const response = await fetch(
      `${FOLDERS_API_URL}/${encodeURIComponent(id)}`,
      {
        method: "PUT",
        headers: await getAuthHeaders(),
        body: JSON.stringify({ name }),
      },
    );
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to rename folder: ${response.statusText}`);
    }
    return response.json();
  }

  async deleteFolder(id: string): Promise<void> {
    const response = await fetch(
      `${FOLDERS_API_URL}/${encodeURIComponent(id)}`,
      {
        method: "DELETE",
        headers: await getAuthHeaders(),
      },
    );
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to delete folder: ${response.statusText}`);
    }
  }

  async moveCanvasToFolder(
    canvasId: string,
    folderId: string | null,
  ): Promise<void> {
    const response = await fetch(
      `${API_BASE_URL}/${encodeURIComponent(canvasId)}/folder`,
      {
        method: "PUT",
        headers: await getAuthHeaders(),
        body: JSON.stringify({ folderId }),
      },
    );
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to move canvas: ${response.statusText}`);
    }
  }

  async shareCanvas(
    id: string,
    isPublic: boolean,
  ): Promise<{ id: string; isPublic: boolean; shareId?: string | null }> {
    const response = await fetch(
      `${API_BASE_URL}/${encodeURIComponent(id)}/share`,
      {
        method: isPublic ? "POST" : "DELETE",
        headers: await getAuthHeaders(),
      },
    );
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) {
        throw new AuthError("User is not authenticated");
      }
      throw new Error(`Failed to update share state: ${response.statusText}`);
    }
    return response.json();
  }
}
