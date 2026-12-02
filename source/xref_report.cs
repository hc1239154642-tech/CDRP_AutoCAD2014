using System;
using System.IO;
using System.Text;
using Autodesk.AutoCAD.DatabaseServices;
using Autodesk.AutoCAD.Runtime;

[assembly: CommandClass(typeof(Cdrp.XrefReport))]

namespace Cdrp
{
    public sealed class XrefReport
    {
        [CommandMethod("CDRP_XREF_REPORT")]
        public static void WriteReport()
        {
            var database = HostApplicationServices.WorkingDatabase;
            string output = Environment.GetEnvironmentVariable("CDRP_XREF_REPORT_FILE");
            using (var writer = new StreamWriter(output, false, new UTF8Encoding(false)))
            {
                XrefGraph graph = database.GetHostDwgXrefGraph(true);
                for (int i = 1; i < graph.NumNodes; i++)
                {
                    XrefGraphNode node = graph.GetXrefNode(i);
                    XrefStatus status = node.XrefStatus;
                    var reference = status == XrefStatus.Resolved ? node.Database : null;
                    string found = reference == null ? "" : reference.Filename;
                    writer.WriteLine(Encode(node.Name) + "\t" + status + "\t" + Encode(found));
                }
                writer.WriteLine("COMPLETE");
            }
        }

        private static string Encode(string value)
        {
            return Convert.ToBase64String(Encoding.UTF8.GetBytes(value ?? ""));
        }
    }
}
