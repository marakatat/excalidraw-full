import React, { useState } from "react";

import clsx from "clsx";

import { FilledButton } from "@excalidraw/excalidraw/components/FilledButton";

import {
  FreedrawIcon,
  LoadIcon,
  TrashIcon,
  share,
} from "@excalidraw/excalidraw/components/icons";

import { timeAgo } from "../utils/time";

import { useAtom, useSetAtom } from "../app-jotai";
import {
  userAtom,
  createCanvasDialogAtom,
  renameCanvasDialogAtom,
} from "../app-jotai";

import "./MyCreationsTab.scss";

import type { CanvasMetadata, FolderMetadata } from "../data/storage";

interface MyCreationsTabProps {
  canvases: readonly CanvasMetadata[];
  folders: readonly FolderMetadata[];
  selectedFolderId: string;
  onSelectFolder: (folderId: string) => void;
  supportsFolders: boolean;
  supportsShare: boolean;
  onFolderCreate: (name: string) => void;
  onFolderDelete: (id: string) => void;
  onCanvasMoveToFolder: (canvasId: string, folderId: string | null) => void;
  onCanvasShare: (canvas: CanvasMetadata) => void;
  onCanvasSelect: (id: string) => void;
  onCanvasDelete: (id: string) => void;
  currentCanvasId: string | null;
}

export const MyCreationsTab: React.FC<MyCreationsTabProps> = ({
  canvases,
  folders,
  selectedFolderId,
  onSelectFolder,
  supportsFolders,
  supportsShare,
  onFolderCreate,
  onFolderDelete,
  onCanvasMoveToFolder,
  onCanvasShare,
  onCanvasSelect,
  onCanvasDelete,
  currentCanvasId,
}) => {
  const [user] = useAtom(userAtom);
  const setCreateCanvasDialog = useSetAtom(createCanvasDialogAtom);
  const setRenameCanvasDialog = useSetAtom(renameCanvasDialogAtom);
  const [newFolderName, setNewFolderName] = useState("");
  const [showNewFolderInput, setShowNewFolderInput] = useState(false);

  const filteredCanvases = canvases.filter((canvas) => {
    if (selectedFolderId === "all") {
      return true;
    }
    if (selectedFolderId === "unfiled") {
      return !canvas.folderId;
    }
    return canvas.folderId === selectedFolderId;
  });

  const sortedCanvases = [...filteredCanvases].sort(
    (a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime(),
  );

  const handleCreateFolderSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (newFolderName.trim()) {
      onFolderCreate(newFolderName.trim());
      setNewFolderName("");
      setShowNewFolderInput(false);
    }
  };

  return (
    <div className="my-creations-tab">
      <div style={{ marginBottom: "0.75rem" }}>
        <FilledButton
          label="Create New Canvas"
          onClick={() => setCreateCanvasDialog({ isOpen: true })}
          fullWidth
        >
          Create New Canvas
        </FilledButton>
      </div>

      {supportsFolders && (
        <div className="my-creations-tab__folders">
          <div className="my-creations-tab__folders-row">
            <select
              className="my-creations-tab__folder-select"
              value={selectedFolderId}
              onChange={(e) => onSelectFolder(e.target.value)}
              aria-label="Filter by folder"
            >
              <option value="all">All Drawings ({canvases.length})</option>
              <option value="unfiled">
                Unfiled ({canvases.filter((c) => !c.folderId).length})
              </option>
              {folders.map((folder) => (
                <option key={folder.id} value={folder.id}>
                  {folder.name} (
                  {canvases.filter((c) => c.folderId === folder.id).length})
                </option>
              ))}
            </select>
            <button
              type="button"
              className="my-creations-tab__folder-btn"
              title="New folder"
              onClick={() => setShowNewFolderInput((prev) => !prev)}
            >
              + Folder
            </button>
            {selectedFolderId !== "all" && selectedFolderId !== "unfiled" && (
              <button
                type="button"
                className="my-creations-tab__folder-btn my-creations-tab__folder-btn--danger"
                title="Delete selected folder"
                onClick={() => onFolderDelete(selectedFolderId)}
              >
                {TrashIcon}
              </button>
            )}
          </div>

          {showNewFolderInput && (
            <form
              onSubmit={handleCreateFolderSubmit}
              className="my-creations-tab__folder-form"
            >
              <input
                type="text"
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Folder name..."
                autoFocus
              />
              <button type="submit" className="my-creations-tab__folder-btn">
                Add
              </button>
            </form>
          )}
        </div>
      )}

      <div className="my-creations-tab__grid">
        {sortedCanvases.length === 0 ? (
          <div className="my-creations-tab__empty">
            {LoadIcon}
            <p>No saved canvases in this view.</p>
            <p>
              Create a new canvas to get started. It will be saved{" "}
              {user ? "to your Supabase cloud account" : "in your browser"}.
            </p>
          </div>
        ) : (
          sortedCanvases.map((canvas) => (
            <div
              key={canvas.id}
              className={clsx("my-creations-tab__card", {
                "my-creations-tab__card--active": canvas.id === currentCanvasId,
              })}
              onClick={() => onCanvasSelect(canvas.id)}
            >
              {canvas.thumbnail ? (
                <img
                  src={canvas.thumbnail}
                  alt={canvas.name}
                  className="my-creations-tab__card-thumbnail"
                />
              ) : (
                <div className="my-creations-tab__card-thumbnail--placeholder">
                  Empty
                </div>
              )}
              <div className="my-creations-tab__card-info">
                <div className="my-creations-tab__card-details">
                  <span className="my-creations-tab__card-name">
                    {canvas.name}
                  </span>
                  <span className="my-creations-tab__card-date">
                    {timeAgo(canvas.updatedAt)}
                    {canvas.isPublic ? " • Public" : ""}
                  </span>
                </div>
                <div className="my-creations-tab__card-actions">
                  {supportsShare && (
                    <button
                      className={clsx("my-creations-tab__card-rename", {
                        "my-creations-tab__card-share--active": canvas.isPublic,
                      })}
                      title={
                        canvas.isPublic
                          ? "Disable public share link"
                          : "Create & copy public share link"
                      }
                      onClick={(e) => {
                        e.stopPropagation();
                        onCanvasShare(canvas);
                      }}
                    >
                      {share}
                    </button>
                  )}
                  <button
                    className="my-creations-tab__card-rename"
                    title="Rename canvas"
                    onClick={(e) => {
                      e.stopPropagation();
                      setRenameCanvasDialog({
                        isOpen: true,
                        canvasId: canvas.id,
                        currentName: canvas.name,
                      });
                    }}
                  >
                    {FreedrawIcon}
                  </button>
                  <button
                    className="my-creations-tab__card-delete"
                    title="Delete canvas"
                    onClick={(e) => {
                      e.stopPropagation();
                      onCanvasDelete(canvas.id);
                    }}
                  >
                    {TrashIcon}
                  </button>
                </div>
              </div>
              {supportsFolders && folders.length > 0 && (
                <div
                  className="my-creations-tab__card-folder"
                  onClick={(e) => e.stopPropagation()}
                >
                  <select
                    value={canvas.folderId || ""}
                    onChange={(e) =>
                      onCanvasMoveToFolder(
                        canvas.id,
                        e.target.value ? e.target.value : null,
                      )
                    }
                    aria-label="Move canvas to folder"
                  >
                    <option value="">Unfiled</option>
                    {folders.map((folder) => (
                      <option key={folder.id} value={folder.id}>
                        {folder.name}
                      </option>
                    ))}
                  </select>
                </div>
              )}
            </div>
          ))
        )}
      </div>
    </div>
  );
};
