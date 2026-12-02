using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text;
using Autodesk.AutoCAD.ApplicationServices.Core;
using Autodesk.AutoCAD.DatabaseServices;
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
                            if (name.EndsWith(extension, StringComparison.OrdinalIgnoreCase))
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
                                log.WriteLine("MEDIA\t" + Encode(media) + "\t" +
                                    Encode(validator.GetLocaleMediaName(settings, media)) + "\t" +
                                    (physical ? size.X.ToString("0.###", CultureInfo.InvariantCulture) : "") + "\t" +
                                    (physical ? size.Y.ToString("0.###", CultureInfo.InvariantCulture) : ""));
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

        private static string SafeName(string name)
        {
            foreach (char c in Path.GetInvalidFileNameChars()) name = name.Replace(c, '_');
            return name;
        }

        private static void WritePage(Database db, ObjectId layoutId, string file, string style, string ratio, string device, string media)
        {
            using (var tr = db.TransactionManager.StartTransaction())
            using (var settings = new PlotSettings(false))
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
                if (settings.PlotConfigurationName.IndexOf("PDF", StringComparison.OrdinalIgnoreCase) < 0)
                    throw new InvalidOperationException("Select a PDF output device");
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
