using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text;
using Autodesk.AutoCAD.ApplicationServices.Core;
using Autodesk.AutoCAD.DatabaseServices;
using Autodesk.AutoCAD.Geometry;
using Autodesk.AutoCAD.PlottingServices;
using Autodesk.AutoCAD.Runtime;

[assembly: CommandClass(typeof(Cdrp.LayoutPlot))]

namespace Cdrp
{
    public static class LayoutPlot
    {
        [CommandMethod("CDRP_M06_PLOT_CATALOG")]
        public static void ReadCatalog()
        {
            var db = HostApplicationServices.WorkingDatabase;
            var manager = LayoutManager.Current;
            string device = Environment.GetEnvironmentVariable("CDRP_PLOT_DEVICE");
            using (var log = new StreamWriter(Environment.GetEnvironmentVariable("CDRP_PLOT_REPORT")))
            using (var tr = db.TransactionManager.StartTransaction())
            {
                try
                {
                    var layout = (Layout)tr.GetObject(manager.GetLayoutId(manager.CurrentLayout), OpenMode.ForRead);
                    using (var settings = new PlotSettings(layout.ModelType))
                    {
                        settings.CopyFrom(layout);
                        var validator = PlotSettingsValidator.Current;
                        validator.RefreshLists(settings);
                        foreach (string name in validator.GetPlotDeviceList())
                            log.WriteLine("DEVICE\t" + Encode(name));
                        string extension = db.PlotStyleMode ? ".ctb" : ".stb";
                        log.WriteLine("STYLE_MODE\t" + extension.Substring(1));
                        foreach (string name in validator.GetPlotStyleSheetList())
                            log.WriteLine("STYLE\t" + Encode(name));
                        if (!String.IsNullOrEmpty(device))
                        {
                            validator.SetPlotConfigurationName(settings, device, null);
                            validator.RefreshLists(settings);
                            foreach (string media in validator.GetCanonicalMediaNameList(settings))
                            {
                                validator.SetCanonicalMediaName(settings, media);
                                bool physical = settings.PlotPaperUnits != PlotPaperUnit.Pixels;
                                if (physical) validator.SetPlotPaperUnits(settings, PlotPaperUnit.Millimeters);
                                var size = settings.PlotPaperSize;
                                var margins = settings.PlotPaperMargins;
                                log.WriteLine("MEDIA\t" + Encode(media) + "\t" +
                                    Encode(validator.GetLocaleMediaName(settings, media)) + "\t" +
                                    size.X.ToString("0.###", CultureInfo.InvariantCulture) + "\t" +
                                    size.Y.ToString("0.###", CultureInfo.InvariantCulture) + "\t" + (physical ? "MM" : "PX") + "\t" +
                                    (size.X - margins.MinPoint.X - margins.MaxPoint.X).ToString("0.###", CultureInfo.InvariantCulture) + "\t" +
                                    (size.Y - margins.MinPoint.Y - margins.MaxPoint.Y).ToString("0.###", CultureInfo.InvariantCulture));
                            }
                        }
                    }
                }
                catch (System.Exception ex) { log.WriteLine("ERROR\t" + ex.Message); }
                log.WriteLine("COMPLETE");
            }
        }

        private static string Encode(string value)
        {
            return Convert.ToBase64String(Encoding.UTF8.GetBytes(value));
        }

        [CommandMethod("CDRP_M06_LAYOUT_BATCH")]
        public static void Run()
        {
            var db = HostApplicationServices.WorkingDatabase;
            var manager = LayoutManager.Current;
            string previous = manager.CurrentLayout;
            var layouts = new List<KeyValuePair<int, string>>();
            using (var tr = db.TransactionManager.StartTransaction())
            {
                var dictionary = (DBDictionary)tr.GetObject(db.LayoutDictionaryId, OpenMode.ForRead);
                foreach (DBDictionaryEntry entry in dictionary)
                {
                    var layout = (Layout)tr.GetObject(entry.Value, OpenMode.ForRead);
                    if (!layout.ModelType)
                        layouts.Add(new KeyValuePair<int, string>(layout.TabOrder, layout.LayoutName));
                }
            }
            layouts.Sort((a, b) => a.Key.CompareTo(b.Key));
            string directory = Environment.GetEnvironmentVariable("CDRP_PLOT_OUTPUT");
            string style = Environment.GetEnvironmentVariable("CDRP_PLOT_STYLE");
            string ratio = Environment.GetEnvironmentVariable("CDRP_PLOT_SCALE");
            short previousBackground = Convert.ToInt16(Application.GetSystemVariable("BACKGROUNDPLOT"));
            using (var log = new StreamWriter(Environment.GetEnvironmentVariable("CDRP_PLOT_REPORT")))
            {
                try
                {
                    Application.SetSystemVariable("BACKGROUNDPLOT", (short)0);
                    int index = 0;
                    foreach (var pair in layouts)
                    {
                        index++;
                        try
                        {
                            string name = pair.Value;
                            manager.CurrentLayout = name;
                            string file = Path.Combine(directory, index.ToString("D3") + "_" + SafeName(name) + ".pdf");
                            WritePage(db, manager.GetLayoutId(name), file, style, ratio,
                                Environment.GetEnvironmentVariable("CDRP_PLOT_DEVICE"),
                                Environment.GetEnvironmentVariable("CDRP_PLOT_MEDIA"));
                            log.WriteLine("PDF\t" + Path.GetFileName(file));
                        }
                        catch (System.Exception ex) { log.WriteLine("ERROR\t" + pair.Value + ": " + ex.Message); }
                    }
                    if (layouts.Count == 0) log.WriteLine("ERROR\tNo paper-space layouts");
                    log.WriteLine("COMPLETE");
                }
                finally
                {
                    try { manager.CurrentLayout = previous; }
                    finally { Application.SetSystemVariable("BACKGROUNDPLOT", previousBackground); }
                }
            }
        }

        [CommandMethod("CDRP_M06_MODEL_BATCH")]
        public static void RunModel()
        {
            var db = HostApplicationServices.WorkingDatabase;
            var manager = LayoutManager.Current;
            var editor = Application.DocumentManager.MdiActiveDocument.Editor;
            string previous = manager.CurrentLayout;
            string model = "Model";
            string style = Environment.GetEnvironmentVariable("CDRP_PLOT_STYLE");
            string device = Environment.GetEnvironmentVariable("CDRP_PLOT_DEVICE");
            string output = Environment.GetEnvironmentVariable("CDRP_PLOT_OUTPUT");
            bool png = Environment.GetEnvironmentVariable("CDRP_PLOT_SCOPE") == "model-png";
            short background = Convert.ToInt16(Application.GetSystemVariable("BACKGROUNDPLOT"));
            using (var log = new StreamWriter(Environment.GetEnvironmentVariable("CDRP_PLOT_REPORT")))
            {
                try
                {
                    Application.SetSystemVariable("BACKGROUNDPLOT", (short)0);
                    manager.CurrentLayout = model;
                    var layoutId = manager.GetLayoutId(manager.CurrentLayout);
                    using (var originalView = editor.GetCurrentView())
                    {
                        try
                        {
                            foreach (string line in File.ReadLines(Environment.GetEnvironmentVariable("CDRP_PLOT_FRAMES")))
                            {
                                string[] parts = line.Split('\t');
                                string index = parts[0];
                                try
                                {
                                    if (parts.Length != 8) throw new InvalidOperationException("Invalid frame plot record");
                                    double x1 = Number(parts[1]), y1 = Number(parts[2]), x2 = Number(parts[3]), y2 = Number(parts[4]);
                                    using (var view = editor.GetCurrentView())
                                    {
                                        view.PerspectiveEnabled = false;
                                        view.ViewDirection = Vector3d.ZAxis;
                                        view.Target = Point3d.Origin;
                                        view.ViewTwist = 0;
                                        view.CenterPoint = new Point2d((x1 + x2) / 2, (y1 + y2) / 2);
                                        view.Width = (x2 - x1) * 1.1;
                                        view.Height = (y2 - y1) * 1.1;
                                        editor.SetCurrentView(view);
                                    }
                                    string media = Encoding.UTF8.GetString(Convert.FromBase64String(parts[5]));
                                    string file = Path.Combine(output, "Frame_" + Int32.Parse(index).ToString("D3") + (png ? ".png" : ".pdf"));
                                    WritePage(db, layoutId, file, style, parts[7], device, media,
                                        new Extents2d(x1, y1, x2, y2), Boolean.Parse(parts[6]), png);
                                    log.WriteLine((png ? "PNG" : "PDF") + "\t" + Path.GetFileName(file));
                                }
                                catch (System.Exception ex) { log.WriteLine("ERROR\tFrame " + index + ": " + ex.Message); }
                            }
                        }
                        finally { editor.SetCurrentView(originalView); }
                    }
                    log.WriteLine("COMPLETE");
                }
                finally
                {
                    try { manager.CurrentLayout = previous; }
                    finally { Application.SetSystemVariable("BACKGROUNDPLOT", background); }
                }
            }
        }

        private static double Number(string value)
        {
            return Double.Parse(value, CultureInfo.InvariantCulture);
        }

        private static string SafeName(string name)
        {
            foreach (char c in Path.GetInvalidFileNameChars()) name = name.Replace(c, '_');
            return name;
        }

        private static void CheckPrintableArea(PlotSettings settings, Extents2d window, bool rotate, double scale)
        {
            var size = settings.PlotPaperSize;
            var margins = settings.PlotPaperMargins;
            double width = size.X - margins.MinPoint.X - margins.MaxPoint.X;
            double height = size.Y - margins.MinPoint.Y - margins.MaxPoint.Y;
            if (rotate) { double swap = width; width = height; height = swap; }
            if ((window.MaxPoint.X - window.MinPoint.X) * scale > width + 0.05 ||
                (window.MaxPoint.Y - window.MinPoint.Y) * scale > height + 0.05)
                throw new InvalidOperationException("Frame exceeds printable area at fixed scale; choose full-bleed media or fit");
        }

        private static void WritePage(Database db, ObjectId layoutId, string file, string style, string ratio, string device, string media,
                                      Extents2d? window = null, bool rotate = false, bool png = false)
        {
            using (var tr = db.TransactionManager.StartTransaction())
            using (var settings = new PlotSettings(window.HasValue))
            {
                var layout = (Layout)tr.GetObject(layoutId, OpenMode.ForRead);
                settings.CopyFrom(layout);
                var validator = PlotSettingsValidator.Current;
                if (!String.IsNullOrEmpty(device))
                {
                    validator.SetPlotConfigurationName(settings, device, null);
                    validator.RefreshLists(settings);
                    if (!String.IsNullOrEmpty(media)) validator.SetCanonicalMediaName(settings, media);
                }
                if (settings.PlotConfigurationName.IndexOf(png ? "PNG" : "PDF", StringComparison.OrdinalIgnoreCase) < 0)
                    throw new InvalidOperationException("Output driver does not match file format");
                validator.RefreshLists(settings);
                if (!String.IsNullOrEmpty(style))
                {
                    string extension = db.PlotStyleMode ? ".ctb" : ".stb";
                    if (!style.EndsWith(extension, StringComparison.OrdinalIgnoreCase))
                        throw new InvalidOperationException("Plot style type must match " + extension);
                    bool installed = false;
                    foreach (string sheet in validator.GetPlotStyleSheetList())
                        if (String.Equals(sheet, style, StringComparison.OrdinalIgnoreCase)) installed = true;
                    if (!installed) throw new InvalidOperationException("Plot style is not installed: " + style);
                    validator.SetCurrentStyleSheet(settings, style);
                    settings.PlotPlotStyles = true;
                }
                if (window.HasValue)
                {
                    validator.SetPlotWindowArea(settings, window.Value);
                    validator.SetPlotType(settings, Autodesk.AutoCAD.DatabaseServices.PlotType.Window);
                    validator.SetPlotRotation(settings, rotate ? PlotRotation.Degrees090 : PlotRotation.Degrees000);
                    validator.SetPlotCentered(settings, true);
                    if (png && settings.PlotPaperUnits != PlotPaperUnit.Pixels)
                        throw new InvalidOperationException("PNG driver media must use pixels");
                    if (!png) validator.SetPlotPaperUnits(settings, PlotPaperUnit.Millimeters);
                    if (!png && ratio != "fit")
                        CheckPrintableArea(settings, window.Value, rotate, Number(ratio.Split(':')[0]));
                }
                if (ratio == "fit")
                {
                    validator.SetUseStandardScale(settings, true);
                    validator.SetStdScaleType(settings, StdScaleType.ScaleToFit);
                }
                else if (!String.IsNullOrEmpty(ratio))
                {
                    if (settings.PlotPaperUnits != PlotPaperUnit.Millimeters)
                        throw new InvalidOperationException("Custom scale requires millimeter paper units");
                    string[] terms = ratio.Split(':');
                    validator.SetUseStandardScale(settings, false);
                    validator.SetCustomPrintScale(settings, new CustomScale(
                        Double.Parse(terms[0], CultureInfo.InvariantCulture), Double.Parse(terms[1], CultureInfo.InvariantCulture)));
                }
                if (File.Exists(file) || PlotFactory.ProcessPlotState != ProcessPlotState.NotPlotting)
                    throw new InvalidOperationException("Destination exists or AutoCAD is plotting");
                using (var info = new PlotInfo { Layout = layoutId, OverrideSettings = settings })
                using (var check = new PlotInfoValidator { MediaMatchingPolicy = MatchingPolicy.MatchDisabled })
                using (var page = new PlotPageInfo())
                using (var engine = PlotFactory.CreatePublishEngine())
                {
                    check.Validate(info);
                    engine.BeginPlot(null, null);
                    engine.BeginDocument(info, db.Filename, null, 1, true, file);
                    engine.BeginPage(page, info, true, null);
                    engine.BeginGenerateGraphics(null);
                    engine.EndGenerateGraphics(null);
                    engine.EndPage(null);
                    engine.EndDocument(null);
                    engine.EndPlot(null);
                }
            }
        }
    }
}
