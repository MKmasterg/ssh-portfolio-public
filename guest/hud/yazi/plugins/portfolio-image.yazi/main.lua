local M = {}

function M:peek(job)
  local size = string.format("%dx%d", math.max(1, job.area.w), math.max(1, job.area.h))
  local output, err = Command("chafa")
    :arg({ "--format", "symbols", "--colors", "16", "--animate", "off", "--threads", "1", "--size", size, "--", tostring(job.file.url) })
    :output()
  if not output or not output.status.success then
    return ya.preview_widget(job, ui.Text("Image preview unavailable. Press Enter to open."):area(job.area):wrap(ui.Wrap.YES))
  end
  ya.preview_widget(job, ui.Text.parse(output.stdout):area(job.area))
end

function M:seek() end

return M
