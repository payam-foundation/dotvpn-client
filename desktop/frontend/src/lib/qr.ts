import jsQR from "jsqr";

function imageDataFromBitmap(bitmap: ImageBitmap): ImageData {
  const canvas = document.createElement("canvas");
  canvas.width = bitmap.width;
  canvas.height = bitmap.height;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("canvas");
  ctx.drawImage(bitmap, 0, 0);
  return ctx.getImageData(0, 0, canvas.width, canvas.height);
}

/** Decode the first QR payload from an ImageBitmap, or null. */
export async function decodeQrFromImageBitmap(bitmap: ImageBitmap): Promise<string | null> {
  try {
    const data = imageDataFromBitmap(bitmap);
    const code = jsQR(data.data, data.width, data.height, { inversionAttempts: "attemptBoth" });
    return code?.data?.trim() || null;
  } finally {
    bitmap.close();
  }
}

/** Decode a QR from a File / Blob (drag-drop or clipboard image). */
export async function decodeQrFromFile(file: Blob): Promise<string | null> {
  const bitmap = await createImageBitmap(file);
  return decodeQrFromImageBitmap(bitmap);
}

/** True when the DataTransfer / clipboard item looks like an image file. */
export function isImageFile(file: File | null | undefined): boolean {
  if (!file) return false;
  if (file.type.startsWith("image/")) return true;
  return /\.(png|jpe?g|gif|webp|bmp)$/i.test(file.name);
}

/** First image File from a drag/paste DataTransfer, if any. */
export function imageFileFromDataTransfer(dt: DataTransfer | null | undefined): File | null {
  if (!dt) return null;
  for (const file of Array.from(dt.files ?? [])) {
    if (isImageFile(file)) return file;
  }
  for (const item of Array.from(dt.items ?? [])) {
    if (item.kind === "file" && item.type.startsWith("image/")) {
      return item.getAsFile();
    }
  }
  return null;
}
