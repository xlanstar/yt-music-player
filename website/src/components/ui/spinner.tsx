import { Loader2Icon } from "lucide-react";
import type React from "react";
import { clsx } from "cn/lite";

export function Spinner({
  className,
  ...props
}: React.ComponentProps<typeof Loader2Icon>): React.ReactElement {
  return (
    <Loader2Icon
      aria-label="Loading"
      className={clsx("animate-spin", className)}
      role="status"
      {...props}
    />
  );
}
