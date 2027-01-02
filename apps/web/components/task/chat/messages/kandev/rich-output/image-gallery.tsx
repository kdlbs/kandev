"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ImagePreviewDialog } from "@/components/task/chat/image-preview-dialog";

type GalleryImage = { id: string; src: string; alt: string; node: HTMLElement };

type Gallery = {
  images: readonly GalleryImage[];
  register: (image: GalleryImage) => () => void;
};

const GalleryContext = createContext<Gallery | null>(null);

function byDocumentOrder(a: GalleryImage, b: GalleryImage) {
  return a.node.compareDocumentPosition(b.node) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1;
}

/** Joins the open image previews of one rich output, in the order their cards appear. */
export function RichOutputImageGalleryProvider({ children }: { children: ReactNode }) {
  const [registered, setRegistered] = useState<ReadonlyMap<string, GalleryImage>>(new Map());
  const register = useCallback((image: GalleryImage) => {
    setRegistered((previous) => new Map(previous).set(image.id, image));
    return () =>
      setRegistered((previous) => {
        const next = new Map(previous);
        next.delete(image.id);
        return next;
      });
  }, []);
  const images = useMemo(() => [...registered.values()].sort(byDocumentOrder), [registered]);
  const gallery = useMemo(() => ({ images, register }), [images, register]);
  return <GalleryContext.Provider value={gallery}>{children}</GalleryContext.Provider>;
}

/** An image preview that can step to its siblings in the surrounding gallery. */
export function GalleryImagePreview({
  src,
  alt,
  thumbnailClassName,
}: {
  src: string;
  alt: string;
  thumbnailClassName: string;
}) {
  const id = useId();
  const gallery = useContext(GalleryContext);
  const register = gallery?.register;
  const [node, setNode] = useState<HTMLDivElement | null>(null);

  useEffect(() => {
    if (node && register) return register({ id, src, alt, node });
  }, [id, src, alt, node, register]);

  return (
    <div ref={setNode} className="flex justify-center py-2">
      <ImagePreviewDialog
        src={src}
        alt={alt}
        gallery={gallery?.images}
        initialImageId={id}
        thumbnailClassName={thumbnailClassName}
      />
    </div>
  );
}
